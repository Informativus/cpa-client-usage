#!/usr/bin/env python3
"""Load the actual C ABI library and exercise wire format, replay and persistence."""
import base64
import ctypes as c
import datetime
import json
from pathlib import Path
import sys
import tempfile

class Buffer(c.Structure):
    _fields_ = [('ptr', c.c_void_p), ('len', c.c_size_t)]

Call = c.CFUNCTYPE(c.c_int, c.c_char_p, c.c_void_p, c.c_size_t, c.POINTER(Buffer))
Free = c.CFUNCTYPE(None, c.c_void_p, c.c_size_t)
Shutdown = c.CFUNCTYPE(None)

class Host(c.Structure):
    _fields_ = [('version', c.c_uint32), ('ctx', c.c_void_p), ('call', c.c_void_p), ('free', c.c_void_p)]

class Plugin(c.Structure):
    _fields_ = [('version', c.c_uint32), ('call', Call), ('free', Free), ('shutdown', Shutdown)]

lib = c.CDLL(str(Path(sys.argv[1]).resolve()))
lib.cliproxy_plugin_init.argtypes = [c.POINTER(Host), c.POINTER(Plugin)]
host, plugin = Host(1, None, None, None), Plugin()
assert lib.cliproxy_plugin_init(c.byref(host), c.byref(plugin)) == 0

def rpc(method, value):
    raw = json.dumps(value).encode()
    buf = c.create_string_buffer(raw)
    out = Buffer()
    assert plugin.call(method.encode(), buf, len(raw), c.byref(out)) == 0
    try:
        reply = json.loads(c.string_at(out.ptr, out.len))
    finally:
        plugin.free(out.ptr, out.len)
    assert reply['ok'], reply
    return reply['result']

with tempfile.TemporaryDirectory(prefix='cpa-native-test-') as temp:
    db = str(Path(temp) / 'usage #1.sqlite')
    config = base64.b64encode(f'database_path: {json.dumps(db, ensure_ascii=False)}\ntimezone: Asia/Shanghai\n'.encode()).decode()
    reg = rpc('plugin.register', {'schema_version': 11, 'config_yaml': config})
    assert reg['capabilities']['usage_plugin']
    rpc('management.register', {'BasePath': '/v0/management', 'ResourceBasePath': '/v0/resource/plugins/client-usage'})
    for i, (key, provider, total) in enumerate([('sk-client-one-123456','codex',150), ('sk-client-one-123456','gemini',170), ('sk-client-two-123456','codex',300)]):
        event = {'RequestID': f'event-{i}', 'TraceID':'same-http-trace', 'APIKey':key,'IsNativeKey':True,'Provider':provider,'AuthID':f'account-{provider}', 'Model':f'model-{provider}', 'RequestedAt':'2026-12-06T01:00:00Z','Latency':2000000000,'Stream':True,'Detail':{'InputTokens':100,'OutputTokens':50,'ReasoningTokens':20,'CachedTokens':30,'TotalTokens':total}}
        rpc('usage.handle', event)
        rpc('usage.handle', event)

    def get(path, query=None):
        response = rpc('management.handle', {'Method':'GET','Path':path,'Query':query or {}})
        assert response['StatusCode'] == 200, response
        return base64.b64decode(response['Body'])

    query={'start':['2026-12-06'], 'end':['2026-12-06']}
    report=json.loads(get('/v0/management/plugins/client-usage/report',query))
    assert report['totals']['total']==620 and report['totals']['calls']==3, report
    assert len(report['clients'])==2 and len(report['providers'])==2
    assert report['health']['duplicates_since_start']==3
    query['provider']=['gemini']
    assert json.loads(get('/v0/management/plugins/client-usage/report',query))['totals']['total']==170
    denied=rpc('management.handle', {'Method':'GET','Path':'/v0/resource/plugins/client-usage/dashboard'})
    assert denied['StatusCode']==401
    shell=get('/v0/management/plugins/client-usage/dashboard').decode()
    assert '__CPA_BOOT__' not in shell and 'sk-client-one-123456' not in shell
    plugin.shutdown()
    rpc('plugin.register',{'schema_version':11,'config_yaml':config})
    query.pop('provider')
    assert json.loads(get('/v0/management/plugins/client-usage/report',query))['totals']['calls']==3
    plugin.shutdown()
    assert b'sk-client-one-123456' not in Path(db).read_bytes()

    quality_db = str(Path(temp) / 'quality.sqlite')
    quality_config = base64.b64encode(f'database_path: {json.dumps(quality_db, ensure_ascii=False)}\ntimezone: Asia/Shanghai\n'.encode()).decode()
    rpc('plugin.register', {'schema_version':11, 'config_yaml':quality_config})
    common = {'APIKey':'synthetic-accounting-client','IsNativeKey':True,'Provider':'claude','Model':'model-claude','RequestedAt':'2026-12-06T01:00:00Z'}
    rpc('usage.handle', {**common, 'RequestID':'cache-create-only','Detail':{'InputTokens':100,'OutputTokens':50,'CachedTokens':40,'CacheReadTokens':0,'CacheCreationTokens':40,'TotalTokens':190}})
    rpc('usage.handle', {**common, 'RequestID':'partial-total','Detail':{'InputTokens':100,'OutputTokens':50}})
    report = json.loads(get('/v0/management/plugins/client-usage/report', query))
    assert report['counting'] == 'usage records'
    assert report['totals']['cache_read'] == 0 and report['totals']['cache_write'] == 40
    assert report['totals']['total'] == 190 and report['totals']['calls'] == 2
    assert report['totals']['incomplete_usage'] == 1 and report['totals']['missing_usage'] == 0
    plugin.shutdown()

print('PASS: native ABI, two client keys, Codex/Gemini split, replay dedup, privacy, restart persistence, explicit-zero cache read and incomplete totals')

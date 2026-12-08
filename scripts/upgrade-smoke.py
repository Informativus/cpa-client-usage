#!/usr/bin/env python3
"""Verify real published-library upgrades in isolated processes, using synthetic data only."""
import base64
import ctypes as c
import json
from pathlib import Path
import subprocess
import sys
import tempfile


def child(library, database, mode):
    class Buffer(c.Structure):
        _fields_ = [('ptr', c.c_void_p), ('len', c.c_size_t)]
    Call = c.CFUNCTYPE(c.c_int, c.c_char_p, c.c_void_p, c.c_size_t, c.POINTER(Buffer))
    Free = c.CFUNCTYPE(None, c.c_void_p, c.c_size_t)
    Shutdown = c.CFUNCTYPE(None)
    class Host(c.Structure):
        _fields_ = [('version', c.c_uint32), ('ctx', c.c_void_p), ('call', c.c_void_p), ('free', c.c_void_p)]
    class Plugin(c.Structure):
        _fields_ = [('version', c.c_uint32), ('call', Call), ('free', Free), ('shutdown', Shutdown)]
    lib = c.CDLL(library)
    lib.cliproxy_plugin_init.argtypes = [c.POINTER(Host), c.POINTER(Plugin)]
    host, plugin = Host(1, None, None, None), Plugin()
    assert lib.cliproxy_plugin_init(c.byref(host), c.byref(plugin)) == 0

    def rpc(method, value):
        raw = json.dumps(value).encode()
        request, out = c.create_string_buffer(raw), Buffer()
        assert plugin.call(method.encode(), request, len(raw), c.byref(out)) == 0
        try:
            result = json.loads(c.string_at(out.ptr, out.len))
        finally:
            plugin.free(out.ptr, out.len)
        assert result['ok'], result
        return result['result']

    def manage(path, body=None):
        result = rpc('management.handle', {'Method': 'GET' if body is None else 'POST',
            'Path': '/v0/management/plugins/client-usage/' + path,
            'Query': {'start': ['2026-12-06'], 'end': ['2026-12-06']},
            'Body': '' if body is None else base64.b64encode(json.dumps(body).encode()).decode()})
        assert result['StatusCode'] == 200, result
        return json.loads(base64.b64decode(result['Body']))

    config = base64.b64encode(f'database_path: {json.dumps(database)}\ntimezone: Asia/Shanghai\n'.encode()).decode()
    rpc('plugin.register', {'schema_version': 11, 'config_yaml': config})
    rpc('management.register', {'BasePath': '/v0/management', 'ResourceBasePath': '/v0/resource/plugins/client-usage'})
    event = {'RequestID': 'upgrade-old-execution', 'APIKey': 'synthetic-upgrade-key-1234', 'IsNativeKey': True,
        'Provider': 'codex', 'Model': 'synthetic-model', 'AuthID': 'synthetic-account',
        'RequestedAt': '2026-12-06T01:00:00Z', 'Detail': {'InputTokens': 100, 'OutputTokens': 50, 'TotalTokens': 150}}
    if mode == 'seed':
        rpc('usage.handle', event)
        rpc('usage.handle', {**event, 'AuthID':'', 'AuthIndex':'synthetic-index', 'RequestID':'upgrade-index-only'})
        manage('keys/sync', {'keys': [{'key': event['APIKey'], 'name': 'Preserved upgrade remark'}]})
    else:
        # Re-delivery during reload is not a new billable record.
        rpc('usage.handle', event)
    before = manage('report')
    assert before['totals']['calls'] == 2 and before['totals']['total'] == 300, before['totals']
    assert before['clients'][0]['name'] == 'Preserved upgrade remark'
    if mode == 'verify':
        fresh = {**event, 'RequestID': 'upgrade-new-execution', 'AuthIndex':'synthetic-index'}
        rpc('usage.handle', fresh)
        after = manage('report')
        assert after['totals']['calls'] == 3 and after['totals']['total'] == 450
        assert len(after['accounts']) == 1 and after['accounts'][0]['total'] == 450
        assert len(before['accounts']) == 2
        assert after['clients'][0]['id'] == before['clients'][0]['id']
    print(json.dumps({'client_id': before['clients'][0]['id'], 'total': before['totals']['total']}))
    plugin.shutdown()


if len(sys.argv) > 1 and sys.argv[1] == '--child':
    child(*sys.argv[2:])
else:
    old, new = (str(Path(p).resolve()) for p in sys.argv[1:3])
    with tempfile.TemporaryDirectory(prefix='cpa-upgrade-audit-') as root:
        database = str(Path(root) / 'history # upgrade.sqlite')
        results = []
        for lib, mode in [(old, 'seed'), (new, 'verify')]:
            raw = subprocess.check_output([sys.executable, __file__, '--child', lib, database, mode], text=True)
            results.append(json.loads(raw))
        assert results[0] == results[1], results
    print('PASS: published native library -> new native library: all history, key identity and remark retained; replay deduplicated; historical index-only and ID-based usage unified')

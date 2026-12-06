#include <stdint.h>
#include <stdlib.h>
typedef struct { void* ptr; size_t len; } cliproxy_buffer;
typedef int (*cliproxy_host_call_fn)(void*, const char*, const uint8_t*, size_t, cliproxy_buffer*);
typedef void (*cliproxy_host_free_fn)(void*, size_t);
typedef struct { uint32_t abi_version; void* host_ctx; cliproxy_host_call_fn call; cliproxy_host_free_fn free_buffer; } cliproxy_host_api;
typedef int (*cliproxy_plugin_call_fn)(char*,uint8_t*,size_t,cliproxy_buffer*);
typedef void (*cliproxy_plugin_free_fn)(void*,size_t);
typedef void (*cliproxy_plugin_shutdown_fn)(void);
typedef struct { uint32_t abi_version; cliproxy_plugin_call_fn call; cliproxy_plugin_free_fn free_buffer; cliproxy_plugin_shutdown_fn shutdown; } cliproxy_plugin_api;
extern int cliproxyPluginCall(char*,uint8_t*,size_t,cliproxy_buffer*);
extern void cliproxyPluginFree(void*,size_t);
extern void cliproxyPluginShutdown(void);
static const cliproxy_host_api* cu_host;
static void cu_set_host(const cliproxy_host_api* h){cu_host=h;}
static int cu_call_host(const char* m,const uint8_t* r,size_t n,cliproxy_buffer* out){if(!cu_host||!cu_host->call)return 1;return cu_host->call(cu_host->host_ctx,m,r,n,out);}
static void cu_free_host(void* p,size_t n){if(cu_host&&cu_host->free_buffer&&p)cu_host->free_buffer(p,n);}

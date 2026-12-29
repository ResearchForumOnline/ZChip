/* A bounded writer-side verification of one complete raw DEFLATE stream.
 * Compile with the pinned libdeflate sources. No code persists after return. */
#include "libdeflate.h"
#ifdef _WIN32
__declspec(dllexport)
#endif
int check_stream(const void *src, size_t n, void *dst, size_t m) {
    if (!src || !dst || !n || !m || n > (32u<<20) || m > (32u<<20) || n+m > (48u<<20)) return 0;
    struct libdeflate_decompressor *d=libdeflate_alloc_decompressor();
    if(!d) return 0;
    size_t consumed=0, written=0;
    enum libdeflate_result status=libdeflate_deflate_decompress_ex(d,src,n,dst,m,&consumed,&written);
    libdeflate_free_decompressor(d);
    return status==LIBDEFLATE_SUCCESS && consumed==n && written==m;
}

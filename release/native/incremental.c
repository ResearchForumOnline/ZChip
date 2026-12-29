/* ZChip Auto. An incremental verifier for a raw DEFLATE stream in our own staged ZIP.
   The zlib library itself is unmodified. No pointers into a Go slice are retained. */
#include <stdlib.h>
#include <stdint.h>
#include <zlib.h>
#define API __declspec(dllexport)
API void *zc_create(void) {
    z_stream *s=(z_stream*)calloc(1,sizeof(*s));
    if(!s) return NULL;
    if(inflateInit2(s,-MAX_WBITS)!=Z_OK){ free(s);return NULL; }
    return s;
}
API int zc_check(void *state, const void *data, unsigned n, void *dest, unsigned m, uint32_t *counts){
    z_stream *s=(z_stream*)state;
    if(!s||!data||!dest||!counts||n>262144||m>262144||!m) return -1;
    s->next_in=(unsigned char*)data; s->avail_in=n;
    s->next_out=(unsigned char*)dest; s->avail_out=m;
    int result=inflate(s,Z_NO_FLUSH);
    counts[0]=n-s->avail_in;
    counts[1]=m-s->avail_out;
    s->next_in=NULL; s->next_out=NULL;
    s->avail_in=0; s->avail_out=0;
    if(result==Z_STREAM_END)return 1;
    if(result==Z_OK&&(counts[0]||counts[1]))return 0;
    return -1;
}
API int zc_destroy(void *state) {
    if (!state) return -1;
    int status=inflateEnd((z_stream*)state);
    free(state);
    return status==Z_OK?0:-1;
}

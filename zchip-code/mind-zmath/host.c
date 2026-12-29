/* ZChip Mind CPU host. ZMath owns the tensor operations and attention.
   The adapter binds borrowed arrays, sets tile sizes and propagates faults. */
#include <engine.h>
#if defined(_WIN32)
#define PUBLIC __declspec(dllexport)
#else
#define PUBLIC __attribute__((visibility("default")))
#endif

#define CHECK(call) do { zmh_result r_ = (call); if (r_.error) return -r_.error; } while (0)

PUBLIC int zchip_run(int op, int param1, int param2,
                     const float *input, size_t nx, const float *weights, size_t nw,
                     const float *bias, size_t nb, float *output, size_t ny,
                     const uint8_t *bytes, size_t nbytes) {
    double scratchpad[256] = {0};
    zmi_engine_ports p = {0};
    p.buf_input_at.data = input; p.buf_input_at.len = nx;
    p.buf_w.data = weights; p.buf_w.len = nw;
    p.buf_b.data = bias; p.buf_b.len = nb;
    p.buf_put.data = output; p.buf_put.len = ny;
    p.buf_byte_at.data = bytes; p.buf_byte_at.len = nbytes;
#ifdef ZCHIP_PACKED_V14
    p.buf_packed.data = bytes; p.buf_packed.len = nbytes;
#endif
    p.buf_scratch.data = scratchpad; p.buf_scratch.len = 256;
    p.buf_write_scratch.data = scratchpad; p.buf_write_scratch.len = 256;
    switch (op) {
    case 0: /* Unpack one tensor with one positive stride. */
        if (ny == 0 || ny > 409600 || !nw || nw > ny || ny % nw ||
            nbytes != (ny * 14 + 7) / 8) return -ZMH_INPUT;
        for (size_t i = 0; i < ny; i += 2048)
            CHECK(zmh_engine_unpack(&p, i, ny-i < 2048 ? ny-i : 2048, ny/nw));
        break;
    case 1: CHECK(zmh_engine_embed(&p, param1, param2)); break;
    case 2: CHECK(zmh_engine_norm(&p)); break;
    case 3: CHECK(zmh_engine_residual(&p)); break;
    case 4: CHECK(zmh_engine_gelu(&p)); break;
    case 5: case 6: case 10: {
        if ((nx != 256 && nx != 1024) || !ny || ny > 1600 || ny % 4 ||
            nw != nx * ny || nb < ny) return -ZMH_INPUT;
        size_t chunk = 8192 / nx;
        size_t chunks = (ny + chunk - 1) / chunk;
        /* A command owns complete rows. A zero unit ID claims the full
           projection. Two units share read-only weights, never a sum. */
        if (param1 < 0 || param1 > 2 || param2 != 0) return -ZMH_INPUT;
        if (param1 == 0 && nbytes != 0) return -ZMH_INPUT;
        if (param1 != 0) {
            if (!bytes || nbytes != chunks) return -ZMH_INPUT;
            for (size_t i = 0; i < chunks; i++)
                if (bytes[i] != 1 && bytes[i] != 2) return -ZMH_INPUT;
        }
        for (size_t row = 0, i = 0; row < ny; row += chunk, i++) {
            if (param1 && bytes[i] != param1) continue;
            size_t n = ny-row < chunk ? ny-row : chunk;
            if (op == 5) CHECK(zmh_engine_serial(&p, row, n, nx));
            else if (op == 10) CHECK(zmh_engine_interference(&p, row, n, nx));
            else CHECK(zmh_engine_tile4(&p, row, n, nx));
        }
        break;
    }
    case 7: CHECK(zmh_engine_cache(&p, param1)); break;
    case 8:
        for (int head = 0; head < 8; ++head) {
            CHECK(zmh_engine_scores(&p, head, param1));
            CHECK(zmh_engine_mix(&p, head, param1));
        }
        break;
    case 9: {
        zmh_result r = zmh_engine_winner(&p);
        if (r.error) return -r.error;
        return (int)r.value;
    }
    default: return -ZMH_INPUT;
    }
    return 0;
}

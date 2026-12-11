#include "opt_core.h"
#include <string.h>
#include <stdlib.h>

#define RAW_KEY_FLAG 0x80000000u

/* ---- tiny float helpers (the FAP API exports almost no libm) ---- */
static uint64_t dbits(double d) {
    uint64_t u;
    memcpy(&u, &d, 8);
    return u;
}

static double dfrombits(uint64_t u) {
    double d;
    memcpy(&d, &u, 8);
    return d;
}

bool opt_is_finite(double d) {
    return ((dbits(d) >> 52) & 0x7FF) != 0x7FF;
}

double opt_fabs(double d) {
    return dfrombits(dbits(d) & ~(1ull << 63));
}

/* true if d is an integer that fits safely into int64 */
bool opt_is_whole(double d) {
    if(!opt_is_finite(d) || opt_fabs(d) >= (double)9.0e15) return false;
    return (double)(int64_t)d == d;
}

/* 2^e for -1022..1023 */
static double pow2(int e) {
    if(e < -1022) return pow2(e + 60) / (double)1152921504606846976.0; /* 2^60 */
    return dfrombits((uint64_t)(e + 1023) << 52);
}

/* ======================= section helpers ======================= */

static void field_free_value(OptField* f) {
    if(f->buf) free(f->buf);
    f->buf = NULL;
    f->len = 0;
    f->count = 0;
    f->float_mask = 0;
    f->i = 0;
    f->f = 0;
}

void opt_section_clear(OptSection* s) {
    for(uint8_t i = 0; i < s->count; i++)
        field_free_value(&s->fields[i]);
    s->count = 0;
}

OptField* opt_section_get(OptSection* s, uint32_t key) {
    for(uint8_t i = 0; i < s->count; i++)
        if(s->fields[i].key == key) return &s->fields[i];
    return NULL;
}

const OptField* opt_section_cget(const OptSection* s, uint32_t key) {
    for(uint8_t i = 0; i < s->count; i++)
        if(s->fields[i].key == key) return &s->fields[i];
    return NULL;
}

OptField* opt_section_put(OptSection* s, uint32_t key) {
    OptField* f = opt_section_get(s, key);
    if(f) {
        field_free_value(f);
        return f;
    }
    if(s->count >= OPT_MAX_FIELDS) return NULL;
    uint8_t pos = s->count;
    while(pos > 0 && s->fields[pos - 1].key > key)
        pos--;
    memmove(&s->fields[pos + 1], &s->fields[pos], sizeof(OptField) * (s->count - pos));
    s->count++;
    f = &s->fields[pos];
    memset(f, 0, sizeof(OptField));
    f->key = key;
    return f;
}

void opt_section_remove(OptSection* s, uint32_t key) {
    for(uint8_t i = 0; i < s->count; i++) {
        if(s->fields[i].key == key) {
            field_free_value(&s->fields[i]);
            memmove(&s->fields[i], &s->fields[i + 1], sizeof(OptField) * (s->count - i - 1));
            s->count--;
            return;
        }
    }
}

void opt_field_set_int(OptSection* s, uint32_t key, int64_t v) {
    OptField* f = opt_section_put(s, key);
    if(!f) return;
    f->type = OptValInt;
    f->i = v;
}

void opt_field_set_number(OptSection* s, uint32_t key, double v) {
    if(opt_is_whole(v)) {
        opt_field_set_int(s, key, (int64_t)v);
        return;
    }
    OptField* f = opt_section_put(s, key);
    if(!f) return;
    f->type = OptValFloat;
    f->f = v;
}

void opt_field_set_text(OptSection* s, uint32_t key, const char* text) {
    OptField* f = opt_section_put(s, key);
    if(!f) return;
    size_t n = strlen(text);
    f->type = OptValText;
    f->buf = malloc(n + 1);
    memcpy(f->buf, text, n + 1);
    f->len = (uint16_t)n;
}

void opt_field_set_bytes(OptSection* s, uint32_t key, const uint8_t* data, uint16_t len) {
    OptField* f = opt_section_put(s, key);
    if(!f) return;
    f->type = OptValBytes;
    f->buf = malloc(len ? len : 1);
    memcpy(f->buf, data, len);
    f->len = len;
}

double opt_field_as_double(const OptField* f) {
    if(f->type == OptValInt) return (double)f->i;
    if(f->type == OptValFloat) return f->f;
    return 0;
}

/* ======================= CBOR reader ======================= */

typedef struct {
    const uint8_t* p;
    size_t len;
    size_t pos;
} Rd;

static bool rd_head(Rd* r, uint8_t* major, uint8_t* ai, uint64_t* val) {
    if(r->pos >= r->len) return false;
    uint8_t b = r->p[r->pos++];
    *major = b >> 5;
    *ai = b & 0x1F;
    if(*ai < 24) {
        *val = *ai;
        return true;
    }
    if(*ai == 31) {
        *val = 0;
        return *major >= 2; /* indefinite only for 2..5, break (7) */
    }
    size_t n;
    switch(*ai) {
    case 24: n = 1; break;
    case 25: n = 2; break;
    case 26: n = 4; break;
    case 27: n = 8; break;
    default: return false;
    }
    if(r->pos + n > r->len) return false;
    uint64_t v = 0;
    for(size_t i = 0; i < n; i++)
        v = (v << 8) | r->p[r->pos++];
    *val = v;
    return true;
}

static bool rd_is_break(Rd* r) {
    return r->pos < r->len && r->p[r->pos] == 0xFF;
}

static bool rd_skip(Rd* r, int depth) {
    if(depth > 16) return false;
    uint8_t major, ai;
    uint64_t val;
    if(!rd_head(r, &major, &ai, &val)) return false;
    switch(major) {
    case 0:
    case 1: return true;
    case 2:
    case 3:
        if(ai == 31) {
            while(!rd_is_break(r)) {
                if(r->pos >= r->len) return false;
                if(!rd_skip(r, depth + 1)) return false;
            }
            r->pos++;
            return true;
        }
        if(val > r->len - r->pos) return false;
        r->pos += (size_t)val;
        return true;
    case 4:
    case 5: {
        if(ai == 31) {
            while(!rd_is_break(r)) {
                if(r->pos >= r->len) return false;
                if(!rd_skip(r, depth + 1)) return false;
            }
            r->pos++;
            return true;
        }
        uint64_t n = (major == 5) ? val * 2 : val;
        for(uint64_t i = 0; i < n; i++)
            if(!rd_skip(r, depth + 1)) return false;
        return true;
    }
    case 6: return rd_skip(r, depth + 1);
    case 7: return ai != 31;
    }
    return false;
}

static double half_to_double(uint16_t h) {
    int e = (h >> 10) & 0x1F;
    int m = h & 0x3FF;
    double v;
    if(e == 0)
        v = m * pow2(-24);
    else if(e != 31)
        v = (m + 1024) * pow2(e - 25);
    else
        v = dfrombits(m ? 0x7FF8000000000000ull : 0x7FF0000000000000ull);
    return (h & 0x8000) ? -v : v;
}

/* Try to read a number item. Returns false (pos unchanged) if not a number. */
static bool rd_number(Rd* r, bool* is_float, int64_t* i, double* f) {
    size_t start = r->pos;
    uint8_t major, ai;
    uint64_t val;
    if(!rd_head(r, &major, &ai, &val)) {
        r->pos = start;
        return false;
    }
    if(major == 0 && val <= INT64_MAX) {
        *is_float = false;
        *i = (int64_t)val;
        return true;
    }
    if(major == 1 && val <= INT64_MAX) {
        *is_float = false;
        *i = -1 - (int64_t)val;
        return true;
    }
    if(major == 7 && (ai == 25 || ai == 26 || ai == 27)) {
        *is_float = true;
        if(ai == 25) {
            *f = half_to_double((uint16_t)val);
        } else if(ai == 26) {
            uint32_t u = (uint32_t)val;
            float fl;
            memcpy(&fl, &u, 4);
            *f = fl;
        } else {
            double d;
            memcpy(&d, &val, 8);
            *f = d;
        }
        return true;
    }
    r->pos = start;
    return false;
}

static bool set_raw(OptField* f, const uint8_t* p, size_t len) {
    f->type = OptValRaw;
    f->buf = malloc(len ? len : 1);
    if(!f->buf) return false;
    memcpy(f->buf, p, len);
    f->len = (uint16_t)len;
    return true;
}

static bool rd_value(Rd* r, OptField* f) {
    size_t start = r->pos;
    bool is_float;
    int64_t iv;
    double fv;
    if(rd_number(r, &is_float, &iv, &fv)) {
        if(is_float) {
            f->type = OptValFloat;
            f->f = fv;
        } else {
            f->type = OptValInt;
            f->i = iv;
        }
        return true;
    }
    uint8_t major, ai;
    uint64_t val;
    if(!rd_head(r, &major, &ai, &val)) return false;
    if((major == 2 || major == 3) && ai != 31) {
        if(val > r->len - r->pos || val > 0xFFFF) return false;
        f->type = (major == 3) ? OptValText : OptValBytes;
        f->buf = malloc((size_t)val + 1);
        if(!f->buf) return false;
        memcpy(f->buf, r->p + r->pos, (size_t)val);
        f->buf[val] = 0;
        f->len = (uint16_t)val;
        r->pos += (size_t)val;
        return true;
    }
    if(major == 4) {
        bool indef = (ai == 31);
        uint64_t n = val;
        bool ok = indef || n <= OPT_MAX_ARRAY;
        uint8_t count = 0;
        uint16_t mask = 0;
        double items[OPT_MAX_ARRAY];
        while(ok) {
            if(indef) {
                if(r->pos >= r->len) return false;
                if(rd_is_break(r)) {
                    r->pos++;
                    break;
                }
            } else if(count >= n) {
                break;
            }
            if(count >= OPT_MAX_ARRAY || !rd_number(r, &is_float, &iv, &fv)) {
                ok = false;
                break;
            }
            items[count] = is_float ? fv : (double)iv;
            if(is_float) mask |= (1u << count);
            count++;
        }
        if(ok) {
            f->type = OptValArray;
            f->count = count;
            f->float_mask = mask;
            memcpy(f->items, items, sizeof(double) * count);
            return true;
        }
    }
    /* fallback: keep raw */
    r->pos = start;
    if(!rd_skip(r, 0)) return false;
    return set_raw(f, r->p + start, r->pos - start);
}

size_t opt_cbor_decode_map(const uint8_t* data, size_t len, OptSection* out) {
    opt_section_clear(out);
    Rd r = {data, len, 0};
    uint8_t major, ai;
    uint64_t n;
    if(!rd_head(&r, &major, &ai, &n) || major != 5) return 0;
    bool indef = (ai == 31);
    uint32_t raw_idx = 0;
    for(uint64_t i = 0;; i++) {
        if(indef) {
            if(r.pos >= r.len) return 0;
            if(rd_is_break(&r)) {
                r.pos++;
                break;
            }
        } else if(i >= n) {
            break;
        }
        size_t pair_start = r.pos;
        size_t kpos = r.pos;
        uint8_t kmaj, kai;
        uint64_t key;
        if(!rd_head(&r, &kmaj, &kai, &key)) return 0;
        if(kmaj == 0 && key < RAW_KEY_FLAG) {
            OptField* f = opt_section_put(out, (uint32_t)key);
            if(!f) {
                if(!rd_skip(&r, 0)) return 0;
                continue;
            }
            if(!rd_value(&r, f)) return 0;
        } else {
            /* non integer key: keep whole pair raw */
            r.pos = kpos;
            if(!rd_skip(&r, 0) || !rd_skip(&r, 0)) return 0;
            OptField* f = opt_section_put(out, RAW_KEY_FLAG | raw_idx++);
            if(f) set_raw(f, data + pair_start, r.pos - pair_start);
        }
    }
    return r.pos;
}

/* ======================= CBOR writer ======================= */

typedef struct {
    uint8_t* p;
    size_t cap;
    size_t pos;
    bool ovf;
} Wr;

static void wr_bytes(Wr* w, const uint8_t* d, size_t n) {
    if(w->pos + n > w->cap) {
        w->ovf = true;
        return;
    }
    memcpy(w->p + w->pos, d, n);
    w->pos += n;
}

static void wr_byte(Wr* w, uint8_t b) {
    wr_bytes(w, &b, 1);
}

static void wr_head(Wr* w, uint8_t major, uint64_t v) {
    uint8_t mt = (uint8_t)(major << 5);
    if(v < 24) {
        wr_byte(w, mt | (uint8_t)v);
    } else if(v <= 0xFF) {
        wr_byte(w, mt | 24);
        wr_byte(w, (uint8_t)v);
    } else if(v <= 0xFFFF) {
        uint8_t b[3] = {mt | 25, (uint8_t)(v >> 8), (uint8_t)v};
        wr_bytes(w, b, 3);
    } else if(v <= 0xFFFFFFFFull) {
        uint8_t b[5] = {mt | 26, (uint8_t)(v >> 24), (uint8_t)(v >> 16), (uint8_t)(v >> 8), (uint8_t)v};
        wr_bytes(w, b, 5);
    } else {
        uint8_t b[9];
        b[0] = mt | 27;
        for(int i = 0; i < 8; i++)
            b[1 + i] = (uint8_t)(v >> (56 - 8 * i));
        wr_bytes(w, b, 9);
    }
}

static void wr_int(Wr* w, int64_t v) {
    if(v >= 0)
        wr_head(w, 0, (uint64_t)v);
    else
        wr_head(w, 1, (uint64_t)(-1 - v));
}

static bool double_to_half(double v, uint16_t* out) {
    uint64_t b = dbits(v);
    uint16_t sign = (b >> 63) ? 0x8000 : 0;
    int exp = (int)((b >> 52) & 0x7FF);
    uint64_t mant = b & ((1ull << 52) - 1);
    if(exp == 0x7FF) return false;
    if(exp == 0 && mant == 0) {
        *out = sign;
        return true;
    }
    int E = exp - 1023 + 15;
    if(E >= 31) return false;
    if(E <= 0) {
        int64_t f = (int64_t)(opt_fabs(v) * (double)16777216.0 + (double)0.5); /* 2^24 */
        if(f > 0x3FF) return false;
        *out = sign | (uint16_t)f;
        return true;
    }
    uint64_t m10 = (mant + (1ull << 41)) >> 42;
    if(m10 >= 1024) {
        m10 = 0;
        E++;
        if(E >= 31) return false;
    }
    *out = sign | (uint16_t)(E << 10) | (uint16_t)m10;
    return true;
}

static void wr_number(Wr* w, bool is_float, int64_t i, double f) {
    if(!is_float || opt_is_whole(f)) {
        wr_int(w, is_float ? (int64_t)f : i);
        return;
    }
    uint16_t h;
    if(double_to_half(f, &h) && opt_fabs(half_to_double(h) - f) <= (double)0.001) {
        uint8_t b[3] = {0xF9, (uint8_t)(h >> 8), (uint8_t)h};
        wr_bytes(w, b, 3);
        return;
    }
    float fl = (float)f;
    if(opt_fabs((double)fl - f) <= (double)1e-6 * (opt_fabs(f) > 1 ? opt_fabs(f) : 1)) {
        uint32_t u;
        memcpy(&u, &fl, 4);
        uint8_t b[5] = {0xFA, (uint8_t)(u >> 24), (uint8_t)(u >> 16), (uint8_t)(u >> 8), (uint8_t)u};
        wr_bytes(w, b, 5);
        return;
    }
    uint64_t u;
    memcpy(&u, &f, 8);
    uint8_t b[9];
    b[0] = 0xFB;
    for(int k = 0; k < 8; k++)
        b[1 + k] = (uint8_t)(u >> (56 - 8 * k));
    wr_bytes(w, b, 9);
}

size_t opt_cbor_encode_map(const OptSection* s, uint8_t* out, size_t cap) {
    Wr w = {out, cap, 0, false};
    wr_head(&w, 5, s->count);
    for(uint8_t k = 0; k < s->count; k++) {
        const OptField* f = &s->fields[k];
        if(f->key & RAW_KEY_FLAG) {
            wr_bytes(&w, f->buf, f->len);
            continue;
        }
        wr_head(&w, 0, f->key);
        switch(f->type) {
        case OptValInt: wr_int(&w, f->i); break;
        case OptValFloat: wr_number(&w, true, 0, f->f); break;
        case OptValText:
            wr_head(&w, 3, f->len);
            wr_bytes(&w, f->buf, f->len);
            break;
        case OptValBytes:
            wr_head(&w, 2, f->len);
            wr_bytes(&w, f->buf, f->len);
            break;
        case OptValArray:
            wr_head(&w, 4, f->count);
            for(uint8_t j = 0; j < f->count; j++) {
                bool fl = (f->float_mask >> j) & 1;
                wr_number(&w, fl, (int64_t)f->items[j], f->items[j]);
            }
            break;
        case OptValRaw: wr_bytes(&w, f->buf, f->len); break;
        }
    }
    return w.ovf ? 0 : w.pos;
}

/* ======================= tag layout ======================= */

static size_t meta_decode(const uint8_t* p, size_t len, bool has[4], uint64_t vals[4]) {
    for(int k = 0; k < 4; k++) {
        has[k] = false;
        vals[k] = 0;
    }
    Rd r = {p, len, 0};
    uint8_t major, ai;
    uint64_t n;
    if(!rd_head(&r, &major, &ai, &n) || major != 5) return 0;
    bool indef = (ai == 31);
    for(uint64_t i = 0;; i++) {
        if(indef) {
            if(r.pos >= r.len) return 0;
            if(rd_is_break(&r)) {
                r.pos++;
                break;
            }
        } else if(i >= n) {
            break;
        }
        size_t kpos = r.pos;
        uint8_t kmaj, kai;
        uint64_t key;
        if(!rd_head(&r, &kmaj, &kai, &key)) return 0;
        if(kmaj != 0) {
            r.pos = kpos;
            if(!rd_skip(&r, 0)) return 0;
            if(!rd_skip(&r, 0)) return 0;
            continue;
        }
        size_t vpos = r.pos;
        uint8_t vmaj, vai;
        uint64_t v;
        if(!rd_head(&r, &vmaj, &vai, &v)) return 0;
        if(key < 4 && vmaj == 0) {
            has[key] = true;
            vals[key] = v;
        } else {
            r.pos = vpos;
            if(!rd_skip(&r, 0)) return 0;
        }
    }
    return r.pos;
}

OptLayoutResult opt_layout_parse(const uint8_t* mem, size_t len, OptLayout* out) {
    memset(out, 0, sizeof(*out));
    if(len < 8 || (mem[0] != 0xE1 && mem[0] != 0xE2)) return OptLayoutNoCC;
    size_t pos = (mem[2] == 0) ? 8 : 4;

    /* TLVs */
    size_t ndef_off = 0, ndef_len = 0;
    bool found = false;
    while(pos < len) {
        uint8_t t = mem[pos++];
        if(t == 0x00) continue;
        if(t == 0xFE) break;
        if(pos >= len) break;
        size_t l = mem[pos++];
        if(l == 0xFF) {
            if(pos + 2 > len) break;
            l = ((size_t)mem[pos] << 8) | mem[pos + 1];
            pos += 2;
        }
        if(t == 0x03) {
            ndef_off = pos;
            ndef_len = l;
            found = true;
            break;
        }
        pos += l;
    }
    if(!found) return OptLayoutNoNdef;
    if(ndef_off + ndef_len > len) ndef_len = len - ndef_off;

    /* NDEF records */
    size_t p = ndef_off, end = ndef_off + ndef_len;
    const size_t mime_len = strlen(OPT_MIME);
    while(p + 3 <= end) {
        uint8_t h = mem[p++];
        uint8_t tnf = h & 0x07;
        bool sr = h & 0x10, il = h & 0x08, me = h & 0x40;
        size_t type_len = mem[p++];
        size_t plen;
        if(sr) {
            plen = mem[p++];
        } else {
            if(p + 4 > end) break;
            plen = ((size_t)mem[p] << 24) | ((size_t)mem[p + 1] << 16) | ((size_t)mem[p + 2] << 8) |
                   mem[p + 3];
            p += 4;
        }
        size_t id_len = 0;
        if(il) {
            if(p >= end) break;
            id_len = mem[p++];
        }
        size_t type_off = p;
        p += type_len + id_len;
        if(p > end || plen > end - p) break;
        if(tnf == 2 && type_len == mime_len && memcmp(mem + type_off, OPT_MIME, mime_len) == 0) {
            out->payload_off = p;
            out->payload_len = plen;
            bool has[4];
            uint64_t v[4];
            size_t meta_len = meta_decode(mem + p, plen, has, v);
            if(!meta_len) return OptLayoutBadMeta;
            size_t main_rel = has[0] ? (size_t)v[0] : meta_len;
            size_t aux_rel = (size_t)v[2];
            out->has_aux = has[2];
            size_t main_size, aux_size = 0;
            if(has[1])
                main_size = (size_t)v[1];
            else if(out->has_aux && aux_rel > main_rel)
                main_size = aux_rel - main_rel;
            else
                main_size = plen > main_rel ? plen - main_rel : 0;
            if(out->has_aux) {
                if(has[3])
                    aux_size = (size_t)v[3];
                else if(main_rel > aux_rel)
                    aux_size = main_rel - aux_rel;
                else
                    aux_size = plen > aux_rel ? plen - aux_rel : 0;
                if(aux_rel + aux_size > plen || aux_size == 0) return OptLayoutBadMeta;
            }
            if(main_rel + main_size > plen || main_size == 0) return OptLayoutBadMeta;
            out->main_off = p + main_rel;
            out->main_size = main_size;
            out->aux_off = p + aux_rel;
            out->aux_size = aux_size;
            return OptLayoutOk;
        }
        p += plen;
        if(me) break;
    }
    return OptLayoutNoRecord;
}

size_t opt_usable_size(uint16_t block_count, uint8_t block_size) {
    size_t total = (size_t)block_count * block_size;
    /* ICODE SLIX2: block 79 is the 16 bit counter, keep it out of the NDEF area */
    if(block_size == 4 && block_count == 80) total = 316;
    if(total > OPT_MAX_MEM) total = OPT_MAX_MEM;
    if(total > 255 * 8) total = 255 * 8;
    return total & ~(size_t)7;
}

size_t opt_layout_init(uint8_t* mem, size_t size, size_t block_size, OptLayout* out) {
    const size_t mime_len = strlen(OPT_MIME);
    if(size % 8 || size > 255 * 8 || size < 64 || block_size == 0) return 0;
    memset(mem, 0, size);

    size_t tlvh = 2;
    size_t msg_len = size - 4 - 1 - tlvh;
    if(msg_len > 0xFE) {
        tlvh += 2;
        msg_len -= 2;
    }
    size_t hdr = 3 + mime_len;
    size_t payload_start = 4 + tlvh + hdr;
    size_t payload_size = msg_len - hdr;
    bool long_rec = false;
    if(payload_size > 255) {
        hdr += 3;
        payload_start += 3;
        payload_size -= 3;
        long_rec = true;
        if(payload_size <= 255) return 0;
    }
    if(payload_size < OPT_AUX_DEFAULT_SIZE + 16) return 0;

    /* aux region at the end, aligned down to block boundary */
    size_t aux_rel = payload_size - OPT_AUX_DEFAULT_SIZE;
    aux_rel -= (payload_start + aux_rel) % block_size;

    size_t o = 0;
    mem[o++] = 0xE1;
    mem[o++] = 0x40;
    mem[o++] = (uint8_t)(size / 8);
    mem[o++] = 0x01;
    mem[o++] = 0x03;
    if(tlvh == 2) {
        mem[o++] = (uint8_t)msg_len;
    } else {
        mem[o++] = 0xFF;
        mem[o++] = (uint8_t)(msg_len >> 8);
        mem[o++] = (uint8_t)msg_len;
    }
    if(long_rec) {
        mem[o++] = 0xC2; /* MB|ME, TNF=2 */
        mem[o++] = (uint8_t)mime_len;
        mem[o++] = 0;
        mem[o++] = 0;
        mem[o++] = (uint8_t)(payload_size >> 8);
        mem[o++] = (uint8_t)payload_size;
    } else {
        mem[o++] = 0xD2; /* MB|ME|SR, TNF=2 */
        mem[o++] = (uint8_t)mime_len;
        mem[o++] = (uint8_t)payload_size;
    }
    memcpy(mem + o, OPT_MIME, mime_len);
    o += mime_len;
    if(o != payload_start) return 0;

    /* meta {2: aux_rel} */
    Wr w = {mem + o, payload_size, 0, false};
    wr_head(&w, 5, 1);
    wr_head(&w, 0, 2);
    wr_head(&w, 0, aux_rel);
    size_t main_rel = w.pos;
    mem[o + main_rel] = 0xA0; /* empty main map */
    mem[o + aux_rel] = 0xA0; /* empty aux map */
    o += payload_size;
    mem[o++] = 0xFE;

    if(out) {
        memset(out, 0, sizeof(*out));
        out->payload_off = payload_start;
        out->payload_len = payload_size;
        out->main_off = payload_start + main_rel;
        out->main_size = aux_rel - main_rel;
        out->has_aux = true;
        out->aux_off = payload_start + aux_rel;
        out->aux_size = payload_size - aux_rel;
    }
    return o;
}

bool opt_write_section(uint8_t* mem, size_t off, size_t size, const OptSection* s) {
    memset(mem + off, 0, size);
    return opt_cbor_encode_map(s, mem + off, size) != 0;
}

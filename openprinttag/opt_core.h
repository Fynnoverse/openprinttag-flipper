#pragma once
/*
 * OpenPrintTag core: CBOR codec, NDEF/TLV layout parsing, section encode.
 * Platform independent (no Furi dependencies) so it can be unit tested on a PC.
 */
#include <stdint.h>
#include <stddef.h>
#include <stdbool.h>

#define OPT_MAX_MEM          1024
#define OPT_MAX_FIELDS       64
#define OPT_MAX_ARRAY        16
#define OPT_SECTION_MAX      512
#define OPT_AUX_DEFAULT_SIZE 32
#define OPT_MIME             "application/vnd.openprinttag"

typedef enum {
    OptValInt, /* signed integer (CBOR major 0/1) */
    OptValFloat, /* CBOR float16/32/64 */
    OptValText, /* CBOR text string */
    OptValBytes, /* CBOR byte string */
    OptValArray, /* array of numbers */
    OptValRaw, /* anything else, kept as raw CBOR of the value */
} OptValType;

typedef struct {
    uint32_t key;
    OptValType type;
    int64_t i;
    double f;
    uint8_t* buf; /* text (NUL terminated), bytes, raw */
    uint16_t len;
    uint8_t count; /* array items */
    uint16_t float_mask; /* bit n set: items[n] is float */
    double items[OPT_MAX_ARRAY];
} OptField;

typedef struct {
    OptField fields[OPT_MAX_FIELDS];
    uint8_t count;
} OptSection;

typedef enum {
    OptLayoutOk,
    OptLayoutNoCC,
    OptLayoutNoNdef,
    OptLayoutNoRecord,
    OptLayoutBadMeta,
} OptLayoutResult;

typedef struct {
    size_t payload_off, payload_len; /* absolute in tag memory */
    size_t main_off, main_size;
    bool has_aux;
    size_t aux_off, aux_size;
} OptLayout;

/* ---- float helpers (no libm) ---- */
bool opt_is_finite(double d);
double opt_fabs(double d);
bool opt_is_whole(double d);

/* ---- section (field list) ---- */
void opt_section_clear(OptSection* s);
OptField* opt_section_get(OptSection* s, uint32_t key);
const OptField* opt_section_cget(const OptSection* s, uint32_t key);
/* returns field cleared of its old value; created if missing (sorted by key) */
OptField* opt_section_put(OptSection* s, uint32_t key);
void opt_section_remove(OptSection* s, uint32_t key);

void opt_field_set_int(OptSection* s, uint32_t key, int64_t v);
void opt_field_set_number(OptSection* s, uint32_t key, double v); /* int if whole */
void opt_field_set_text(OptSection* s, uint32_t key, const char* text);
void opt_field_set_bytes(OptSection* s, uint32_t key, const uint8_t* data, uint16_t len);
double opt_field_as_double(const OptField* f);

/* ---- CBOR ---- */
/* Decode a CBOR map at data into section. Returns bytes consumed or 0 on error. */
size_t opt_cbor_decode_map(const uint8_t* data, size_t len, OptSection* out);
/* Encode section as definite map with keys ascending. Returns bytes written or 0 if no room. */
size_t opt_cbor_encode_map(const OptSection* s, uint8_t* out, size_t cap);

/* ---- tag layout ---- */
OptLayoutResult opt_layout_parse(const uint8_t* mem, size_t mem_len, OptLayout* out);
/* Build an empty OpenPrintTag structure (CC, NDEF, meta, empty main/aux) like the
 * reference nfc_initialize.py. tag_size must be multiple of 8. Returns bytes written or 0. */
size_t opt_layout_init(uint8_t* mem, size_t tag_size, size_t block_size, OptLayout* out);
/* Usable tag size for given geometry (SLIX2 counter block excluded, rounded to 8). */
size_t opt_usable_size(uint16_t block_count, uint8_t block_size);
/* Zero-fill the region and write encoded section. false if it does not fit. */
bool opt_write_section(uint8_t* mem, size_t off, size_t size, const OptSection* s);

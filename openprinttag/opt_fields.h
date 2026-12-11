#pragma once
/* OpenPrintTag field dictionary (from prusa3d/OpenPrintTag data yaml files) */
#include "opt_core.h"

typedef enum {
    FtInt, /* integer, edited with number input */
    FtBigInt, /* integer > int32 (GTIN), edited as text */
    FtNum, /* number, may be float */
    FtText,
    FtUuid,
    FtEnum,
    FtEnumArray,
    FtTime, /* unix timestamp, edited as YYYYMMDD */
    FtColor, /* RGB(A) byte string */
    FtLab, /* [L, a, b] */
} OptFieldType;

typedef struct {
    uint16_t count;
    const char* const* names; /* index = value, NULL = unused */
    const char* const* names_de; /* German display names, NULL = same as names */
} OptEnum;

typedef struct {
    uint16_t key;
    const char* name;
    const char* name_de; /* German UI label */
    OptFieldType type;
    uint8_t max; /* max string bytes / array items */
    const char* unit;
    const OptEnum* en;
} OptFieldDef;

typedef enum {
    OptSecMain,
    OptSecAux,
} OptSecId;

extern const OptFieldDef opt_main_defs[];
extern const size_t opt_main_defs_count;
extern const OptFieldDef opt_aux_defs[];
extern const size_t opt_aux_defs_count;
extern const OptEnum opt_enum_material_class;

const OptFieldDef* opt_defs(OptSecId sec, size_t* count);
const OptFieldDef* opt_find_def(OptSecId sec, uint32_t key);
const char* opt_enum_name(const OptEnum* en, int64_t v);
/* UI label in the current language */
const char* opt_def_name(const OptFieldDef* def);
const char* opt_enum_label(const OptEnum* en, int64_t v);

/* Human readable value. `full` = verbose (enum arrays spelled out). */
void opt_format_value(const OptFieldDef* def, const OptField* f, char* out, size_t n, bool full);

/* number formatting without printf float support */
void opt_fmt_number(char* out, size_t n, double v);
void opt_fmt_int(char* out, size_t n, int64_t v);

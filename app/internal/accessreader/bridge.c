//go:build linux || windows || darwin

#include "bridge.h"

#define GO_MDB_BIND_SIZE 65536
#define GO_MDB_BLOB_BUFFER (MDB_BIND_SIZE * 64)
#define GO_MDB_BLOB_LIMIT (32u * 1024u * 1024u)

GoMdbReader *go_mdb_open_reader(const char *path, const char *table_name, int *error) {
    GoMdbReader *reader = calloc(1, sizeof(*reader));
    if (!reader) return NULL;
    reader->mdb = go_mdb_open(path, error);
    if (!reader->mdb) goto fail;
    reader->table = mdb_read_table_by_name(reader->mdb, (char *)table_name, MDB_TABLE);
    if (!reader->table) goto fail;
    if (reader->table->num_cols > 256 || reader->table->num_real_idxs > 65535) {
        if (!reader->mdb->go_error) reader->mdb->go_error = GO_MDB_ERROR_SCHEMA;
        goto fail;
    }
    if (!mdb_read_columns(reader->table) || reader->mdb->go_error) goto fail;
    mdb_set_bind_size(reader->mdb, GO_MDB_BIND_SIZE);
    mdb_set_boolean_fmt_numbers(reader->mdb);
    mdb_set_date_fmt(reader->mdb, "%Y-%m-%d %H:%M:%S.%f");
    mdb_set_shortdate_fmt(reader->mdb, "%Y-%m-%d %H:%M:%S.%f");
    unsigned int count = reader->table->num_cols;
    if (!reader->table->columns || reader->table->columns->len < count) {
        if (!reader->mdb->go_error) reader->mdb->go_error = GO_MDB_ERROR_SCHEMA;
        goto fail;
    }
    if (count > 0) {
        reader->values = calloc(count, sizeof(*reader->values));
        reader->lengths = calloc(count, sizeof(*reader->lengths));
        reader->nulls = calloc(count, sizeof(*reader->nulls));
        if (!reader->values || !reader->lengths || !reader->nulls) goto fail;
        for (unsigned int index = 0; index < count; index++) {
            MdbColumn *column = g_ptr_array_index(reader->table->columns, index);
            if (!column) {
                if (!reader->mdb->go_error) reader->mdb->go_error = GO_MDB_ERROR_SCHEMA;
                goto fail;
            }
            reader->values[index] = calloc(column->col_type == MDB_OLE ? GO_MDB_BLOB_BUFFER : GO_MDB_BIND_SIZE, 1);
            if (!reader->values[index] || mdb_bind_column(reader->table, index + 1,
                    reader->values[index], &reader->lengths[index]) < 0) goto fail;
        }
    }
    mdb_rewind_table(reader->table);
    return reader;
fail:
    if (reader->mdb && reader->mdb->go_error) *error = reader->mdb->go_error;
    go_mdb_close_reader(reader);
    return NULL;
}

void go_mdb_close_reader(GoMdbReader *reader) {
    if (!reader) return;
    if (reader->values) {
        unsigned int count = reader->table ? reader->table->num_cols : 0;
        for (unsigned int index = 0; index < count; index++) free(reader->values[index]);
    }
    free(reader->values);
    free(reader->lengths);
    free(reader->nulls);
    if (reader->table) mdb_free_tabledef(reader->table);
    if (reader->mdb) mdb_close(reader->mdb);
    free(reader);
}

MdbColumn *go_mdb_column(GoMdbReader *reader, int index) {
    if (!reader || !reader->table || !reader->table->columns || index < 0 ||
            (unsigned int)index >= reader->table->columns->len) return NULL;
    return g_ptr_array_index(reader->table->columns, index);
}

MdbColumn *go_mdb_schema_column(MdbTableDef *table, unsigned int index) {
    if (!table || !table->columns || index >= table->columns->len) return NULL;
    return g_ptr_array_index(table->columns, index);
}

MdbCatalogEntry *go_mdb_entry(GPtrArray *catalog, unsigned int index) {
    if (!catalog || index >= catalog->len) return NULL;
    return g_ptr_array_index(catalog, index);
}

MdbProperties *go_mdb_property_block(MdbCatalogEntry *entry, unsigned int index) {
    if (!entry || !entry->props || index >= entry->props->len) return NULL;
    return g_ptr_array_index(entry->props, index);
}

MdbPropertyEntry *go_mdb_property_entry(MdbProperties *block, unsigned int index) {
    if (!block || !block->entries || index >= block->entries->len) return NULL;
    return g_ptr_array_index(block->entries, index);
}

int go_mdb_is_null(GoMdbReader *reader, int index) {
    if (!reader || !reader->table || !reader->nulls || index < 0 ||
            (unsigned int)index >= reader->table->num_cols) return 1;
    return reader->nulls[index];
}
int go_mdb_memo_too_large(GoMdbReader *reader, int index) {
    MdbColumn *col = go_mdb_column(reader, index);
    if (!col || !reader->mdb || !reader->mdb->fmt) return 0;
    return col->col_type == MDB_MEMO && col->cur_value_len >= MDB_MEMO_OVERHEAD &&
        col->cur_value_start >= 0 &&
        (size_t)col->cur_value_start + 4 <= (size_t)reader->mdb->fmt->pg_size &&
        (mdb_get_int32(reader->mdb->pg_buf, col->cur_value_start) & 0x3fffffff) > GO_MDB_BIND_SIZE / 2;
}
int go_mdb_length(GoMdbReader *reader, int index) {
    if (!reader || !reader->table || !reader->lengths || index < 0 ||
            (unsigned int)index >= reader->table->num_cols) return 0;
    return reader->lengths[index];
}
const char *go_mdb_text(GoMdbReader *reader, int index) {
    if (!reader || !reader->table || !reader->values || index < 0 ||
            (unsigned int)index >= reader->table->num_cols || !reader->values[index]) return "";
    return reader->values[index];
}

int go_mdb_next(GoMdbReader *reader) {
    if (!reader || !reader->table || !reader->mdb) return -1;
    int fetched = mdb_fetch_row(reader->table);
    if (reader->mdb->go_error) return -1;
    if (!fetched) return 0;
    MdbHandle *mdb = reader->mdb;
    int start;
    size_t size;
    if (reader->table->cur_row == 0 ||
            mdb_find_row(mdb, (int)(reader->table->cur_row - 1), &start, &size) < 0) {
        if (!mdb->go_error) mdb->go_error = GO_MDB_ERROR_ROW;
        return -1;
    }
    start &= 0x1fff;
    unsigned int num_cols = reader->table->num_cols;
    if (num_cols > 0) {
        if (!reader->nulls) return -1;
        MdbField *fields = calloc(num_cols, sizeof(*fields));
        if (!fields) return -1;
        int count = mdb_crack_row(reader->table, start, size, fields);
        if (count < 0) {
            if (!mdb->go_error) mdb->go_error = GO_MDB_ERROR_ROW;
            free(fields);
            return -1;
        }
        for (unsigned int index = 0; index < num_cols; index++) {
            if (fields[index].colnum < num_cols) {
                reader->nulls[fields[index].colnum] = fields[index].is_null;
            }
        }
        free(fields);
    }
    return 1;
}

/* Resets per-row error and iconv state without moving the cursor. mdb_fetch_row advances
 * cur_row immediately after mdb_read_row (whether mdb_read_row succeeded or recorded a row/text
 * decode error) and leaves cur_row untouched when mdb_read_next_dpg stops before reading a row,
 * so neither in-fetch (status < 0) nor post-fetch (status == 1) quarantine should increment
 * cur_row here (ENG-GO-001). */
void go_mdb_reset_row_state(GoMdbReader *reader) {
    if (!reader || !reader->mdb) return;
    reader->mdb->go_error = 0;
#ifdef HAVE_ICONV
    if (reader->mdb->iconv_in != (iconv_t)-1) {
        iconv(reader->mdb->iconv_in, NULL, NULL, NULL, NULL);
    }
#endif
}

void go_mdb_clear_row_error(GoMdbReader *reader) {
    go_mdb_reset_row_state(reader);
}

void *go_mdb_blob(GoMdbReader *reader, int index, size_t *size) {
    *size = 0;
    MdbColumn *col = go_mdb_column(reader, index);
    if (!col || !reader->mdb || reader->mdb->go_error) return NULL;
    if (col->col_type == MDB_OLE) {
        if (col->cur_value_len == 0) return calloc(1, 1);
        if (!col->bind_ptr || col->cur_value_len < MDB_MEMO_OVERHEAD ||
                (mdb_get_int32(col->bind_ptr, 0) & 0x3fffffff) > GO_MDB_BLOB_LIMIT) return NULL;
        return mdb_ole_read_full(reader->mdb, col, size);
    }
    if (col->cur_value_len == 0) return calloc(1, 1);
    if (col->cur_value_len < 0 || col->cur_value_start < 0 ||
            (size_t)col->cur_value_start + (size_t)col->cur_value_len > (size_t)reader->mdb->fmt->pg_size) {
        if (!reader->mdb->go_error) reader->mdb->go_error = GO_MDB_ERROR_ROW;
        return NULL;
    }
    *size = (size_t)col->cur_value_len;
    void *value = malloc(*size);
    if (value) memcpy(value, reader->mdb->pg_buf + col->cur_value_start, *size);
    return value;
}
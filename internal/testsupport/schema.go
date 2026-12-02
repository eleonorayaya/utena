package testsupport

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/database"
)

type Column struct {
	Name    string
	Kind    string
	NotNull bool
}

// Index is a primary key (named TABLE_pkey), a UNIQUE constraint (named
// TABLE_COLUMNS_key) or a CREATE INDEX, so the two databases agree on names.
type Index struct {
	Name    string
	Unique  bool
	Columns []string
}

type ForeignKey struct {
	Columns  []string
	Target   string
	OnDelete string
}

type Table struct {
	Columns     []Column
	Indexes     []Index
	ForeignKeys []ForeignKey
}

type SchemaInfo map[string]Table

// Schema reads the tables of db from its catalog. Kinds are strict: only the
// declared types the record uses are accepted, per database, and any other type
// fails the test with its name.
func Schema(t testing.TB, db *database.DB) SchemaInfo {
	t.Helper()
	var s SchemaInfo
	OnDialect(t, db, Arms{
		Postgres: func(t testing.TB) { s = postgresSchema(t, db.Gorm()) },
		SQLite:   func(t testing.TB) { s = sqliteSchema(t, db.Gorm()) },
	})
	for _, table := range s {
		sort.Slice(table.Indexes, func(i, j int) bool { return table.Indexes[i].Name < table.Indexes[j].Name })
		sort.Slice(table.ForeignKeys, func(i, j int) bool {
			return strings.Join(table.ForeignKeys[i].Columns, ",") < strings.Join(table.ForeignKeys[j].Columns, ",")
		})
	}
	return s
}

func kindOf(t testing.TB, kinds map[string]string, table, column, declared string) string {
	t.Helper()
	kind, ok := kinds[strings.ToLower(declared)]
	require.True(t, ok, "%s.%s has the declared type %q, which this database does not accept", table, column, declared)
	return kind
}

var postgresKinds = map[string]string{
	"text":                     "text",
	"timestamp with time zone": "timestamp",
	"jsonb":                    "json",
	"integer":                  "integer",
	"bigint":                   "integer",
	"smallint":                 "integer",
}

var sqliteKinds = map[string]string{
	"text":      "text",
	"datetime":  "timestamp",
	"json_text": "json",
	"integer":   "integer",
	"int":       "integer",
	"bigint":    "integer",
	"smallint":  "integer",
}

var onDelete = map[string]string{"a": "no action", "r": "restrict", "c": "cascade", "n": "set null", "d": "set default"}

func postgresSchema(t testing.TB, g *gorm.DB) SchemaInfo {
	t.Helper()
	s := SchemaInfo{}
	var cols []struct {
		Tbl, Col, Declared string
		NotNull            bool
	}
	require.NoError(t, g.Raw(`SELECT c.relname AS tbl, a.attname AS col, format_type(a.atttypid, a.atttypmod) AS declared, a.attnotnull AS not_null
		FROM pg_attribute a JOIN pg_class c ON c.oid = a.attrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind = 'r' AND a.attnum > 0 AND NOT a.attisdropped
		ORDER BY c.relname, a.attnum`).Scan(&cols).Error)
	for _, c := range cols {
		table := s[c.Tbl]
		table.Columns = append(table.Columns, Column{Name: c.Col, Kind: kindOf(t, postgresKinds, c.Tbl, c.Col, c.Declared), NotNull: c.NotNull})
		s[c.Tbl] = table
	}

	var idx []struct {
		Tbl, Idx, Cols  string
		Unique, Primary bool
		HasConstraint   bool
	}
	require.NoError(t, g.Raw(`SELECT t.relname AS tbl, i.relname AS idx, ix.indisunique AS "unique", ix.indisprimary AS "primary",
			EXISTS (SELECT 1 FROM pg_constraint k WHERE k.conindid = ix.indexrelid AND k.contype = 'u') AS has_constraint,
			string_agg(a.attname, ',' ORDER BY k.ord) AS cols
		FROM pg_index ix JOIN pg_class t ON t.oid = ix.indrelid JOIN pg_class i ON i.oid = ix.indexrelid JOIN pg_namespace n ON n.oid = t.relnamespace
		CROSS JOIN LATERAL unnest(ix.indkey) WITH ORDINALITY AS k(attnum, ord)
		JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = k.attnum
		WHERE n.nspname = 'public'
		GROUP BY t.relname, i.relname, ix.indisunique, ix.indisprimary, ix.indexrelid`).Scan(&idx).Error)
	for _, i := range idx {
		columns := strings.Split(i.Cols, ",")
		name := i.Idx
		switch {
		case i.Primary:
			name = i.Tbl + "_pkey"
		case i.HasConstraint:
			name = i.Tbl + "_" + strings.Join(columns, "_") + "_key"
		}
		table := s[i.Tbl]
		table.Indexes = append(table.Indexes, Index{Name: name, Unique: i.Unique, Columns: columns})
		s[i.Tbl] = table
	}

	var fks []struct {
		Tbl, Target, Cols, TargetCols, Del string
	}
	require.NoError(t, g.Raw(`SELECT c.conrelid::regclass::text AS tbl, c.confrelid::regclass::text AS target, c.confdeltype::text AS del,
			(SELECT string_agg(a.attname, ',' ORDER BY k.ord) FROM unnest(c.conkey) WITH ORDINALITY AS k(attnum, ord) JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum) AS cols,
			(SELECT string_agg(a.attname, ',' ORDER BY k.ord) FROM unnest(c.confkey) WITH ORDINALITY AS k(attnum, ord) JOIN pg_attribute a ON a.attrelid = c.confrelid AND a.attnum = k.attnum) AS target_cols
		FROM pg_constraint c WHERE c.contype = 'f' AND c.connamespace = 'public'::regnamespace`).Scan(&fks).Error)
	for _, f := range fks {
		table := s[f.Tbl]
		table.ForeignKeys = append(table.ForeignKeys, ForeignKey{Columns: strings.Split(f.Cols, ","), Target: fmt.Sprintf("%s(%s)", f.Target, f.TargetCols), OnDelete: onDelete[f.Del]})
		s[f.Tbl] = table
	}
	return s
}

func sqliteSchema(t testing.TB, g *gorm.DB) SchemaInfo {
	t.Helper()
	s := SchemaInfo{}
	var names []string
	require.NoError(t, g.Raw("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'").Scan(&names).Error)
	for _, name := range names {
		var table Table
		var cols []struct {
			Name, Type string
			Notnull    int
			Pk         int
		}
		require.NoError(t, g.Raw(fmt.Sprintf("SELECT name, type, \"notnull\", pk FROM pragma_table_info('%s') ORDER BY cid", name)).Scan(&cols).Error)
		type pkCol struct {
			name string
			pos  int
		}
		var pks []pkCol
		for _, c := range cols {
			notNull := c.Notnull == 1 || c.Pk > 0
			table.Columns = append(table.Columns, Column{Name: c.Name, Kind: kindOf(t, sqliteKinds, name, c.Name, c.Type), NotNull: notNull})
			if c.Pk > 0 {
				pks = append(pks, pkCol{c.Name, c.Pk})
			}
		}
		if len(pks) > 0 {
			sort.Slice(pks, func(i, j int) bool { return pks[i].pos < pks[j].pos })
			var pk []string
			for _, p := range pks {
				pk = append(pk, p.name)
			}
			table.Indexes = append(table.Indexes, Index{Name: name + "_pkey", Unique: true, Columns: pk})
		}

		var list []struct {
			Name, Origin string
			Unique       int
		}
		require.NoError(t, g.Raw(fmt.Sprintf("SELECT name, origin, \"unique\" FROM pragma_index_list('%s')", name)).Scan(&list).Error)
		for _, i := range list {
			if i.Origin == "pk" {
				continue
			}
			var columns []string
			require.NoError(t, g.Raw(fmt.Sprintf("SELECT name FROM pragma_index_info('%s') ORDER BY seqno", i.Name)).Scan(&columns).Error)
			indexName := i.Name
			if i.Origin == "u" {
				indexName = name + "_" + strings.Join(columns, "_") + "_key"
			}
			table.Indexes = append(table.Indexes, Index{Name: indexName, Unique: i.Unique == 1, Columns: columns})
		}

		var fks []struct {
			ID                        int
			Table, From, To, OnDelete string
		}
		require.NoError(t, g.Raw(fmt.Sprintf("SELECT id, \"table\", \"from\", \"to\", on_delete FROM pragma_foreign_key_list('%s') ORDER BY id, seq", name)).Scan(&fks).Error)
		grouped := map[int]*struct {
			target   string
			from, to []string
			del      string
		}{}
		var order []int
		for _, f := range fks {
			e, ok := grouped[f.ID]
			if !ok {
				e = &struct {
					target   string
					from, to []string
					del      string
				}{target: f.Table, del: strings.ToLower(f.OnDelete)}
				grouped[f.ID] = e
				order = append(order, f.ID)
			}
			e.from = append(e.from, f.From)
			e.to = append(e.to, f.To)
		}
		for _, id := range order {
			e := grouped[id]
			table.ForeignKeys = append(table.ForeignKeys, ForeignKey{Columns: e.from, Target: fmt.Sprintf("%s(%s)", e.target, strings.Join(e.to, ",")), OnDelete: e.del})
		}
		s[name] = table
	}
	return s
}

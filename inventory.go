package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"slices"
)

type entity struct {
	UUID, Name, Kind, Model string
}

type field struct {
	ID        int
	Name      string
	Purpose   string
	TypeName  string
	InputKind string
	Pattern   string
	Limit     int
	Values    []string
	Options   []string
	Issue     string
}

func (f field) HasOption(value string) bool {
	return slices.Contains(f.Options, value)
}

// Slots includes empty inputs and any existing values above a newly lowered limit.
func (f field) Slots() []string {
	slots := make([]string, max(f.Limit, len(f.Values)))
	copy(slots, f.Values)
	return slots
}

func listEntities(ctx context.Context, tx *sql.Tx) ([]entity, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT uuid, name, entity_type, model_name
		FROM demo_entity
		ORDER BY model_name, entity_type = 'application', name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entities []entity
	for rows.Next() {
		var e entity
		if err := rows.Scan(&e.UUID, &e.Name, &e.Kind, &e.Model); err != nil {
			return nil, err
		}
		entities = append(entities, e)
	}
	return entities, rows.Err()
}

func fieldsFor(ctx context.Context, tx *sql.Tx, e entity) ([]field, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT ef.id, f.display_name, coalesce(f.purpose, ''), ft.name,
		       ft.input_kind, coalesce(ft.validation_expr, ''), ef."limit", m.value
		FROM inv_entity_field AS ef
		JOIN inv_entity_type AS et ON et.id = ef.entity_type_id
		JOIN inv_field AS f ON f.id = ef.field_id
		JOIN inv_field_type AS ft ON ft.id = f.field_type_id
		LEFT JOIN inv_entity_metadata AS m ON m.entity_field_id = ef.id AND m.entity_uuid = ?
		WHERE et.name = ?
		ORDER BY f.id, m.rowid`, e.UUID, e.Kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var fields []field
	for rows.Next() {
		var f field
		var value sql.NullString
		if err := rows.Scan(&f.ID, &f.Name, &f.Purpose, &f.TypeName, &f.InputKind, &f.Pattern, &f.Limit, &value); err != nil {
			return nil, err
		}
		if len(fields) == 0 || f.ID != fields[len(fields)-1].ID {
			fields = append(fields, f)
		}
		if value.Valid {
			last := &fields[len(fields)-1]
			last.Values = append(last.Values, value.String)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range fields {
		f := &fields[i]
		if f.InputKind == "selection" {
			f.Options, err = optionsFor(ctx, tx, f.ID)
			if err != nil {
				return nil, err
			}
		}
	}
	return fields, nil
}

func optionsFor(ctx context.Context, tx *sql.Tx, entityFieldID int) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT o.value
		FROM inv_field_option AS o
		JOIN inv_entity_field AS ef ON ef.field_id = o.field_id
		WHERE ef.id = ?
		ORDER BY o.position`, entityFieldID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var options []string
	for rows.Next() {
		var option string
		if err := rows.Scan(&option); err != nil {
			return nil, err
		}
		options = append(options, option)
	}
	return options, rows.Err()
}

func replaceValues(ctx context.Context, tx *sql.Tx, entityUUID string, f field) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM inv_entity_metadata WHERE entity_uuid = ? AND entity_field_id = ?", entityUUID, f.ID); err != nil {
		return err
	}
	for _, value := range f.Values {
		var id [16]byte
		rand.Read(id[:])
		id[6] = id[6]&0x0f | 0x40
		id[8] = id[8]&0x3f | 0x80
		uuid := fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
		if _, err := tx.ExecContext(ctx, "INSERT INTO inv_entity_metadata (uuid, entity_uuid, entity_field_id, value) VALUES (?, ?, ?, ?)", uuid, entityUUID, f.ID, value); err != nil {
			return err
		}
	}
	return nil
}

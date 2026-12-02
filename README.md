# JAAS Inventory Demo

Run `go run .` and open [the inventory editor](http://127.0.0.1:8080). The default database lives in memory and starts with fresh seed data on each run. To retain edits and inspect or change the live database, run `go run . -db inventory.db`.

Select the **production** model and enter up to two **Cost centre** codes. Use the **Environment** dropdown to choose development, testing, staging, or production. Then select its **payments-api** application. It has a single **Criticality (0-9)** field. Both entities have their own **Owner** and **Description** values. Save edits, switch entities, and switch back to see the stored values. Expand an entry under **Field definitions** to see its validation expression and maximum number of values.

Open the **Schema** tab to see the entity relationship diagram and the full initialization SQL. Switching tabs preserves edits in the current form. After structural changes to `schema.ddl`, run `go generate ./...` to rebuild the diagram using Python 3 and SQLite.

## Change the form with SQL

With the server running using `-db inventory.db`, execute this in the same database using a SQLite client. It makes the existing Criticality field available to models.

```sql
INSERT INTO inv_entity_field (entity_type_id, field_id)
SELECT e.id, f.id
FROM inv_entity_type AS e
JOIN inv_field AS f ON f.display_name = 'Criticality (0-9)'
WHERE e.name = 'model'
ON CONFLICT (entity_type_id, field_id) DO NOTHING;
```

Reload **production**. The editor now offers Criticality and validates it using the same single-digit rule as the application. Saving it creates a value for that model.

[schema.ddl](schema.ddl) defines the form. `inv_field` supplies labels and help text, `inv_field_type` supplies the input kind and full-value validation expression, and `inv_entity_field` assigns fields and value limits to entity types. For selection fields, `inv_field_option` defines the allowed values and their display order. `inv_entity_metadata` stores one row per captured value. Clearing an input removes its value. The two demo entity tables supply the models and applications in the sidebar.

The server initializes an empty database from the embedded DDL. To try edits to the DDL itself, rerun `go run .` in memory or point `-db` at a fresh file.

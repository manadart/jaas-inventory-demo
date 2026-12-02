-- The list of entity types that can be annotated.
CREATE TABLE inv_entity_type (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL
);

CREATE UNIQUE INDEX idx_inv_entity_type_name
ON inv_entity_type (name);

INSERT INTO inv_entity_type VALUES
    (1, 'cloud'),
    (2, 'credential'),
    (3, 'controller'),
    (4, 'model'),
    (5, 'application');

-- Types for restricting the value of fields.
-- Validation regular expressions are optional.
CREATE TABLE inv_field_type (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL,
    validation_expr TEXT,
    input_kind TEXT NOT NULL DEFAULT 'text' CHECK (input_kind IN ('text', 'textarea', 'numeric', 'selection'))
);

CREATE UNIQUE INDEX idx_inv_field_type
ON inv_field_type (name);

INSERT INTO inv_field_type VALUES
    (1, 'Free text (unbounded)', NULL, 'textarea'),
    (2, 'Free text (256)', '[\s\S]{0,256}', 'textarea'),
    (3, 'Single line text (64)', '^.{0,64}$', 'text'),
    (4, 'Integer (1)', '^[0-9]$', 'numeric'),
    (5, 'Integer (10)', '^[0-9]{1,10}$', 'numeric'),
    (6, 'Selection', NULL, 'selection');

-- Actual fields displayed for capturing inventory metadata.
CREATE TABLE inv_field (
	id INTEGER PRIMARY KEY,
	display_name TEXT NOT NULL,
    field_type_id INTEGER NOT NULL,
    purpose TEXT,
    FOREIGN KEY (field_type_id) REFERENCES inv_field_type (id)
);

CREATE UNIQUE INDEX idx_inv_field
ON inv_field (display_name);

INSERT INTO inv_field VALUES
    (1, 'Owner', 3, 'Individual or team responsible for providing this service'),
    (2, 'Description', 2, 'Business function and other pertinent facts'),
    (3, 'Criticality (0-9)', 4, 'Who cares if this is up? 0=nobody, 9=wake the president'),
    (4, 'Cost centre', 5, 'Billing code of up to 10 digits'),
    (5, 'Environment', 6, 'Deployment environment for this model');

-- Each selection field defines its own ordered list of possible values.
CREATE TABLE inv_field_option (
    field_id INTEGER NOT NULL REFERENCES inv_field (id),
    position INTEGER NOT NULL CHECK (position > 0),
    value TEXT NOT NULL CHECK (value <> ''),
    PRIMARY KEY (field_id, value),
    UNIQUE (field_id, position)
);

INSERT INTO inv_field_option (field_id, position, value) VALUES
    (5, 1, 'development'),
    (5, 2, 'testing'),
    (5, 3, 'staging'),
    (5, 4, 'production');

-- Fields associated with entity types, plus whether multiple entries can exist.
CREATE TABLE inv_entity_field (
	id INTEGER PRIMARY KEY,
    entity_type_id INTEGER NOT NULL,
    field_id INTEGER NOT NULL,
    "limit" INTEGER NOT NULL DEFAULT 1 CHECK ("limit" >= 1),
    FOREIGN KEY (entity_type_id) REFERENCES inv_entity_type (id),
    FOREIGN KEY (field_id) REFERENCES inv_field (id)
);

CREATE UNIQUE INDEX idx_inv_entity_field
ON inv_entity_field (entity_type_id, field_id);

INSERT INTO inv_entity_field VALUES
    (1, 1, 1, 1),
    (2, 2, 1, 1),
    (3, 3, 1, 1),
    (4, 4, 1, 1),
    (5, 5, 1, 1),
    (6, 1, 2, 1),
    (7, 2, 2, 1),
    (8, 3, 2, 1),
    (9, 4, 2, 1),
    (10, 5, 2, 1),
    (11, 5, 3, 1),
    (12, 4, 4, 2),
    (13, 4, 5, 1);

CREATE TABLE inv_entity_metadata (
	uuid TEXT PRIMARY KEY,
	entity_uuid TEXT NOT NULL,
	entity_field_id INTEGER NOT NULL,
    value TEXT NOT NULL,
	FOREIGN KEY (entity_field_id) REFERENCES inv_entity_field (id)
);

CREATE INDEX idx_inv_entity_metadata
ON inv_entity_metadata (entity_uuid, entity_field_id);

-- Concrete entities for the demo. Applications belong to a model.
CREATE TABLE demo_model (
    uuid TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL UNIQUE
);

CREATE TABLE demo_application (
    uuid TEXT PRIMARY KEY NOT NULL,
    model_uuid TEXT NOT NULL REFERENCES demo_model (uuid),
    name TEXT NOT NULL,
    UNIQUE (model_uuid, name)
);

-- Expose both tables to the same metadata editor.
CREATE VIEW demo_entity AS
SELECT uuid, name, 'model' AS entity_type, name AS model_name
FROM demo_model
UNION ALL
SELECT a.uuid, a.name, 'application', m.name
FROM demo_application AS a
JOIN demo_model AS m ON m.uuid = a.model_uuid;

INSERT INTO demo_model VALUES
    ('10000000-0000-4000-8000-000000000001', 'production'),
    ('10000000-0000-4000-8000-000000000002', 'staging');

INSERT INTO demo_application VALUES
    ('20000000-0000-4000-8000-000000000001', '10000000-0000-4000-8000-000000000001', 'payments-api'),
    ('20000000-0000-4000-8000-000000000002', '10000000-0000-4000-8000-000000000001', 'postgresql'),
    ('20000000-0000-4000-8000-000000000003', '10000000-0000-4000-8000-000000000002', 'payments-api');

INSERT INTO inv_entity_metadata VALUES
    ('30000000-0000-4000-8000-000000000001', '10000000-0000-4000-8000-000000000001', 4, 'Platform engineering'),
    ('30000000-0000-4000-8000-000000000002', '10000000-0000-4000-8000-000000000001', 9, 'Live payment services and their backing database.'),
    ('30000000-0000-4000-8000-000000000003', '10000000-0000-4000-8000-000000000001', 12, '0042'),
    ('30000000-0000-4000-8000-000000000004', '20000000-0000-4000-8000-000000000001', 5, 'Payments team'),
    ('30000000-0000-4000-8000-000000000005', '20000000-0000-4000-8000-000000000001', 10, 'Authorises payments and records the outcome.'),
    ('30000000-0000-4000-8000-000000000006', '20000000-0000-4000-8000-000000000001', 11, '8'),
    ('30000000-0000-4000-8000-000000000007', '10000000-0000-4000-8000-000000000001', 13, 'production');

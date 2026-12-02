"""Generate web/schema.svg from schema.ddl. Run with go generate."""
from html import escape
from pathlib import Path
import sqlite3

root = Path(__file__).resolve().parents[1]
db = sqlite3.connect(":memory:")
db.executescript((root / "schema.ddl").read_text())

# Hand-place the cards so their connectors stay legible in the demo.
positions = {
    "inv_entity_type": (317, 20),
    "inv_field_type": (20, 170),
    "inv_field": (317, 170),
    "inv_field_option": (614, 255),
    "inv_entity_field": (614, 95),
    "inv_entity_metadata": (911, 95),
    "demo_model": (20, 400),
    "demo_application": (317, 400),
    "demo_entity": (614, 400),
}
width = 238
objects = dict(db.execute("SELECT name, type FROM sqlite_master WHERE type IN ('table', 'view') AND name NOT GLOB 'sqlite_*'"))
if objects.keys() != positions.keys():
    raise ValueError(f"Update diagram positions for schema changes: {objects.keys() ^ positions.keys()}")

columns = {}
foreign_keys = {}
for name in positions:
    columns[name] = db.execute("SELECT name, type, pk FROM pragma_table_info(?) ORDER BY cid", (name,)).fetchall()
    keys = db.execute('SELECT "from", "table", "to" FROM pragma_foreign_key_list(?) ORDER BY id, seq', (name,))
    foreign_keys[name] = {col: (parent, key) for col, parent, key in keys}

svg = ['''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1169 589" role="img" aria-labelledby="title description">
<title id="title">Juju inventory entity relationship diagram</title>
<desc id="description">Solid lines connect each parent key to its referencing child column. The crow's foot marks the many side. Dashed arrows show which tables supply the demo_entity view and how its UUID is matched to captured metadata.</desc>
<style>
  text { font: 14px "DejaVu Sans Mono", monospace; fill: #302833; }
  .card { fill: white; stroke: #c9c4cc; }
  .head { fill: #efe7ee; }
  .view .head { fill: #e3edef; }
  .name { font-weight: bold; fill: #532544; }
  .type, .key, .lookup-label { font-size: 12px; }
  .type, .lookup-label { fill: #514d57; }
  .key { fill: #71385b; font-weight: bold; }
  .fk, .lookup { fill: none; stroke-width: 1.7; stroke-linejoin: round; }
  .fk { stroke: #764562; marker-start: url(#one); marker-end: url(#many); }
  .lookup { stroke: #4a6970; stroke-dasharray: 6 4; marker-end: url(#arrow); }
</style>
<defs>
  <marker id="one" markerUnits="userSpaceOnUse" markerWidth="15" markerHeight="18" refX="0" refY="9" orient="auto">
    <path d="M5 3V15 M9 3V15" stroke="#764562" stroke-width="1.5"/>
  </marker>
  <marker id="many" markerUnits="userSpaceOnUse" markerWidth="20" markerHeight="18" refX="20" refY="9" orient="auto">
    <path d="M11 9L20 2 M11 9L20 16" stroke="#764562" stroke-width="1.5" fill="none"/>
    <circle cx="5" cy="9" r="3" stroke="#764562" stroke-width="1.3" fill="white"/>
  </marker>
  <marker id="arrow" markerUnits="userSpaceOnUse" markerWidth="9" markerHeight="10" refX="9" refY="5" orient="auto">
    <path d="M1 1L8 5L1 9" fill="none" stroke="#4a6970" stroke-width="1.5"/>
  </marker>
</defs>''']


def row_y(table, key):
    index = next(i for i, (name, _, _) in enumerate(columns[table]) if name == key)
    return positions[table][1] + 51 + 24 * index


def height(table):
    return 44 + 24 * len(columns[table])


for child, keys in foreign_keys.items():
    for col, (parent, key) in keys.items():
        start, end = positions[parent][0] + width, positions[child][0]
        d = f"M{start} {row_y(parent, key)} H{(start + end) // 2} V{row_y(child, col)} H{end}"
        svg.append(f'<path class="fk" d="{d}"><title>{escape(child)}.{escape(col)} → {escape(parent)}.{escape(key)}</title></path>')

# View sources and the editor's polymorphic UUID lookup are application relationships.
model_bottom = positions["demo_model"][1] + height("demo_model")
view_bottom = positions["demo_entity"][1] + height("demo_entity")
metadata_bottom = positions["inv_entity_metadata"][1] + height("inv_entity_metadata")
svg += [
    f'<path class="lookup" d="M139 {model_bottom} V{view_bottom + 27} H733 V{view_bottom}"><title>demo_model supplies demo_entity</title></path>',
    f'<path class="lookup" d="M555 {row_y("demo_application", "uuid")} H614"><title>demo_application supplies demo_entity</title></path>',
    f'<path class="lookup" d="M852 {row_y("demo_entity", "uuid")} H1030 V{metadata_bottom}"><title>demo_entity.uuid matches inv_entity_metadata.entity_uuid</title></path>',
    '<text class="lookup-label" x="1038" y="350">UUID lookup</text>',
]

for name, (x, y) in positions.items():
    h = height(name)
    svg += [
        f'<g class="{objects[name]}" transform="translate({x} {y})">',
        f'<rect class="card" width="{width}" height="{h}" rx="7"/>',
        f'<path class="head" d="M1 8Q1 1 8 1H{width-8}Q{width-1} 1 {width-1} 8V34H1Z"/>',
        f'<text class="name" x="12" y="23">{escape(name)}</text>',
    ]
    if objects[name] == "view":
        svg.append('<text class="type" x="226" y="23" text-anchor="end">VIEW</text>')
    for i, (col, typ, pk) in enumerate(columns[name]):
        baseline = 56 + 24 * i
        key = " ".join(tag for tag, active in [("PK", pk), ("FK", col in foreign_keys[name])] if active)
        svg.append(f'<text x="12" y="{baseline}">{escape(col)}</text>')
        if key:
            svg.append(f'<text class="key" x="170" y="{baseline}" text-anchor="end">{key}</text>')
        svg.append(f'<text class="type" x="226" y="{baseline}" text-anchor="end">{escape(typ)}</text>')
    svg.append('</g>')

(root / "web/schema.svg").write_text("\n".join(svg + ["</svg>", ""]))

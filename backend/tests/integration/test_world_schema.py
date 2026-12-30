"""A clean Alembic install must accept and return every game enum name."""
import pytest
from sqlalchemy import Enum, text

from app.models import Base


@pytest.mark.asyncio
async def test_migrated_mysql_enum_values(db):
    if db.get_bind().dialect.name != "mysql":
        pytest.skip("Requires the migrated MySQL schema, run scripts/sandbox test")
    columns = await db.execute(text(
        "SELECT table_name, column_name, column_type FROM information_schema.columns "
        "WHERE table_schema = DATABASE() AND data_type = 'enum'"
    ))
    actual = {(table, name): spec for table, name, spec in columns}
    mismatches = {}
    for table in Base.metadata.tables.values():
        for col in table.columns:
            if isinstance(col.type, Enum) and col.type.native_enum:
                key = (table.name, col.name)
                spec = actual.get(key, "")
                values = set(spec[6:-2].split("','")) if spec else set()
                if values != set(col.type.enums):
                    mismatches[key] = values.symmetric_difference(col.type.enums)
    assert not mismatches


@pytest.mark.asyncio
async def test_all_mapped_columns_exist(db):
    from sqlalchemy import inspect

    def missing_columns(connection):
        schema = inspect(connection)
        actual = set(schema.get_table_names())
        return {name: missing for name, table in Base.metadata.tables.items()
                if (missing := set(table.columns.keys()) -
                    ({c["name"] for c in schema.get_columns(name)} if name in actual else set()))}

    assert await (await db.connection()).run_sync(missing_columns) == {}

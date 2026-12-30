"""Space safeguards for the local MySQL container. No pruning or history limits."""
import asyncio
import os
from sqlalchemy import text

from scripts.sandbox_support import require_local


async def storage_headroom(minimum_mb=640):
    require_local()
    # df reports the space on the database volume, which can differ from host storage.
    mysql = os.environ['SANDBOX_MYSQL']
    if not mysql:
        raise RuntimeError("Missing sandbox MySQL container ID")
    process = await asyncio.create_subprocess_exec(
        'docker', 'exec', mysql, 'df', '-Pk', '/var/lib/mysql', stdout=asyncio.subprocess.PIPE)
    stdout, _ = await process.communicate()
    if process.returncode:
        raise RuntimeError('Could not check sandbox database volume')
    available = int(stdout.splitlines()[-1].split()[3]) // 1024
    if available < minimum_mb:
        raise RuntimeError(f"Only {available} MiB left in the Docker database volume, "
                           f"need at least {minimum_mb} MiB. Keep a snapshot and increase "
                           "Docker space or choose a larger volume before resuming.")
    return available


async def compress_tables(connection):
    """Physical InnoDB page compression. The columns and all JSON documents stay intact."""
    require_local()
    for name in ('match_results', 'training_results'):
        mode, size = (await connection.execute(text(
            "SELECT ROW_FORMAT, DATA_LENGTH + INDEX_LENGTH FROM information_schema.tables "
            "WHERE table_schema=DATABASE() AND TABLE_NAME=:name"), {'name': name})).one()
        if mode.lower() == 'compressed':
            continue
        await storage_headroom(max(640, int(size or 0) // 1048576 + 256))
        before = (await connection.execute(text(f"CHECKSUM TABLE {name} EXTENDED"))).one()[1]
        if before is None:
            raise RuntimeError(f"Cannot verify {name}")
        await connection.execute(text(f"ALTER TABLE {name} ROW_FORMAT=COMPRESSED KEY_BLOCK_SIZE=8"))
        after = (await connection.execute(text(f"CHECKSUM TABLE {name} EXTENDED"))).one()[1]
        if before != after:
            raise RuntimeError(f"{name} data changed during compression. Inspect snapshot.")
        print(f"{name} compressed, verified checksum {after}", flush=True)

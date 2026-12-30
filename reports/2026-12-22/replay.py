"""Read-only audit runner for 3903678. Use a temporary Python 3.12 environment
with backend/requirements.txt and aiosqlite installed. Run python replay.py.
Only temporary tests are changed. A passed probe means it ran, not that the
observed behavior was desirable. See README.md for interpretation.
"""
from pathlib import Path
import os
import shutil
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
BACKEND = HERE.parents[1] / 'backend'


def main():
    env = dict(os.environ, DATABASE_URL='sqlite+aiosqlite:///:memory:',
               REDIS_URL='redis://127.0.0.1:1/0', PYTHONDONTWRITEBYTECODE='1',
               PYTHONPATH=str(BACKEND), PYTEST_DISABLE_PLUGIN_AUTOLOAD='1')
    with tempfile.TemporaryDirectory() as tmp:
        tests = Path(tmp) / 'tests'
        shutil.copytree(BACKEND / 'tests', tests)
        conf = tests / 'conftest.py'
        source = conf.read_text().replace('@pytest_asyncio.fixture(scope="session")',
                                          '@pytest_asyncio.fixture')
        source = source.replace(', poolclass=NullPool', '').replace('    yield engine',
            '    from app.models.base import Base\n'
            '    async with engine.begin() as conn:\n'
            '        await conn.run_sync(Base.metadata.create_all)\n'
            '    yield engine')
        conf.write_text(source)
        integration = tests / 'integration'
        baseline = (integration / 'test_transfer_market.py').read_text()
        fixture = baseline.split('class TestValuation:')[0]
        probe = integration / 'test_audit.py'
        probe.write_text(fixture + (HERE / 'observations.py.txt').read_text())
        cmd = [sys.executable, '-m', 'pytest', '-p', 'pytest_asyncio.plugin',
               '-c', os.devnull, '--rootdir', str(tests), '-q', '--disable-warnings',
               '--tb=short']
        subprocess.run(cmd + ['-s', str(probe)], cwd=BACKEND, env=env, check=True)
        if '--baseline' in sys.argv:
            return subprocess.run(cmd + [str(integration / 'test_transfer_market.py'),
                                         str(tests / 'unit')], cwd=BACKEND, env=env).returncode


if __name__ == '__main__':
    sys.exit(main())

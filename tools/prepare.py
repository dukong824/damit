"""Prepare trusted ARM64 programs for Android packaging. Requires Python 3.11+ and Go 1.27.5."""
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import urllib.request
from zipfile import ZipFile

ROOT = Path(__file__).resolve().parents[1]
CACHE = Path(os.environ.get('DAMDA_CACHE', ROOT / '.cache'))
GEN = ROOT / 'app/build/generated/damda'
LIB = GEN / 'jniLibs/arm64-v8a'
ASSETS = GEN / 'assets'
BASE = 'https://repo.maven.apache.org/maven2/io/github/junkfood02/youtubedl-android/'
DIST = {
    'library.aar': (BASE+'library/0.18.1/library-0.18.1.aar',
        '579b5fb480892b1abc2b218c2089699d52759cc8d7ba256bf876453f0365faef'),
    'ffmpeg.aar': (BASE+'ffmpeg/0.18.1/ffmpeg-0.18.1.aar',
        '0a87ffa6cf912b0fe76c1a99b9107f543ee2f247935fae2c71f0822eb7bc5f49'),
    'yt-dlp': ('https://github.com/yt-dlp/yt-dlp/releases/download/2026.12.12/yt-dlp',
        '64dc23fcd1838b1c085d20b4e60c63add7d8847f93348f58f28dc91ddf9a07cf'),
}


def digest(item):
    with item.open('rb') as f:
        return hashlib.file_digest(f, 'sha256').hexdigest()


def verified(name):
    url, expected = DIST[name]
    item = CACHE / name
    if not item.exists():
        tmp = item.with_suffix('.part')
        print('Downloading', name, flush=True)
        with urllib.request.urlopen(url, timeout=200) as source, tmp.open('wb') as target:
            shutil.copyfileobj(source, target)
        if digest(tmp) != expected:
            raise ValueError('Checksum mismatch: ' + name)
        tmp.replace(item)
    if digest(item) != expected:
        raise ValueError('Unexpected checksum: ' + name)
    return item


def prepare():
    for d in (CACHE, LIB, ASSETS):
        d.mkdir(parents=True, exist_ok=True)
    # Package the runtime, not the Kotlin wrappers or their bundled older yt-dlp.
    for package, entries in [('library', ('python', 'python.zip', 'qjs')),
                             ('ffmpeg', ('ffmpeg', 'ffprobe', 'ffmpeg.zip'))]:
        with ZipFile(verified(package + '.aar')) as archive:
            for name in entries:
                name = 'lib' + name + '.so'
                with archive.open('jni/arm64-v8a/' + name) as source, (LIB/name).open('wb') as target:
                    shutil.copyfileobj(source, target)
    shutil.copyfile(verified('yt-dlp'), ASSETS / 'yt-dlp')
    subprocess.run(['go', 'build', '-trimpath', '-buildvcs=false', '-ldflags=-s -w',
                    '-o', str(LIB / 'libdamda.so'), '.'], cwd=ROOT / 'engine', check=True,
                   env=dict(os.environ, GOOS='android', GOARCH='arm64', CGO_ENABLED='0'))


if __name__ == '__main__':
    prepare()

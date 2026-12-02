"""Pinned public source dependencies shared by this branch's BT build entry points."""
from pathlib import Path
import hashlib
import shutil
import subprocess
import tarfile

ASSETS = {
    'libtorrent.tar.gz': ('https://api.github.com/repos/arvidn/libtorrent/tarball/v2.1.3', '5202bee8450f05138a504fcd7175e60911f0a8bf7c6704d79229b2efbf90cec0'),
    'boost-1.92.0.tar.xz': ('https://github.com/boostorg/boost/releases/download/boost-1.92.0/boost-1.92.0-b2-nodocs.tar.xz', 'ea7b982002cc9dfbe59b0b217b206f470dc75f3de0bb2973d844118934d82411'),
    'OpenSSL.xcframework.zip': ('https://github.com/krzyzanowskim/OpenSSL/releases/download/3.6.5000/OpenSSL.xcframework.zip', 'f50188506490c643715489217d32e458d06cee5579399ff616f0ce2038169fea'),
    'try-signal-105cce5.tar.gz': ('https://api.github.com/repos/arvidn/try_signal/tarball/105cce59972f925a33aa6b1c3109e4cd3caf583d', '23c64cde55131f31f26ff7d066762da3c4b7de2b080e0d7bb2d63373521f85a0'),
    'json-3.12.0.hpp': ('https://raw.githubusercontent.com/nlohmann/json/v3.12.0/single_include/nlohmann/json.hpp', 'aaf127c04cb31c406e5b04a63f1ae89369fccde6d8fa7cdda1ed4f32dfc5de63'),
}

def fetch(name):
    cache = Path.home()/'Library/Caches/ShanhaiBT'
    cache.mkdir(parents=True, exist_ok=True)
    output = cache/name
    address, expected = ASSETS[name]
    if not output.exists() or hashlib.sha256(output.read_bytes()).hexdigest() != expected:
        temporary = output.with_suffix(output.suffix+'.part')
        subprocess.run(['curl','--fail','--location','--silent','--show-error','--retry','2','--connect-timeout','20','--max-time','600','--output',str(temporary),address],check=True)
        if hashlib.sha256(temporary.read_bytes()).hexdigest() != expected:
            temporary.unlink(); raise RuntimeError(f'{name}: source checksum mismatch')
        temporary.replace(output)
    return output

def prepare(work):
    work.mkdir(parents=True, exist_ok=True)
    source_root = work/'source'
    if not source_root.exists():
        with tarfile.open(fetch('libtorrent.tar.gz')) as bundle: bundle.extractall(source_root, filter='data')
    source = next(path for path in source_root.iterdir() if path.is_dir())
    signal = source/'deps/try_signal'
    if not (signal/'try_signal.cpp').exists():
        with tarfile.open(fetch('try-signal-105cce5.tar.gz')) as bundle:
            for member in bundle:
                parts = Path(member.name).parts[1:]
                if not parts: continue
                member.name = str(Path(*parts)); bundle.extract(member, signal, filter='data')
    boost_root = work/'boost-source'
    if not boost_root.exists():
        with tarfile.open(fetch('boost-1.92.0.tar.xz')) as bundle:
            members=(member for member in bundle if len(Path(member.name).parts)>1 and (Path(member.name).parts[1]=='boost' or Path(member.name).name=='LICENSE_1_0.txt'))
            bundle.extractall(boost_root, members=members, filter='data')
    boost = next(path for path in boost_root.iterdir() if (path/'boost/version.hpp').exists())
    header = fetch('json-3.12.0.hpp')
    if not (work/'json.hpp').exists() or hashlib.sha256((work/'json.hpp').read_bytes()).hexdigest() != ASSETS['json-3.12.0.hpp'][1]: shutil.copy2(header, work/'json.hpp')
    return source, boost

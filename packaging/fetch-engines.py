#!/usr/bin/env python3
"""Fetch pinned upstream CLI packages and verify known SHA256 digests."""
import hashlib
import pathlib
import subprocess
import tarfile
import urllib.request
ROOT=pathlib.Path(__file__).resolve().parents[1] / ".build" / "engines"
ROOT.mkdir(parents=True,exist_ok=True)
RELEASES=[
 ("pdfcraft","0.23.2","pdfcraft-cli-0.23.2-linux-x86_64.tar.gz","39a39bffa0509b3579639c6588024a7bc3b5e749d7701a41ec41ddcc95b7e4d1"),
 ("wordcraft","0.22.0","wordcraft-0.22.0-linux-x86_64.deb","ca0923d20b50fe2d56a7ac2b663d11375200068e4d8e58816267c4759defa19b"),
]
for repo,version,name,digest in RELEASES:
 dest=ROOT/name
 if not dest.exists():
  tmp=dest.with_suffix(dest.suffix+".partial")
  with urllib.request.urlopen(f"https://github.com/storytold/{repo}/releases/download/v{version}/{name}",timeout=90) as source,tmp.open("wb") as out:
   while data:=source.read(1024*1024):out.write(data)
  if hashlib.file_digest(tmp.open("rb"),"sha256").hexdigest()!=digest:raise RuntimeError("Bad checksum")
  tmp.replace(dest)
 if hashlib.file_digest(dest.open("rb"),"sha256").hexdigest()!=digest:raise RuntimeError("Bad checksum")
 if repo=="pdfcraft":
  with tarfile.open(dest) as archive:archive.extractall(ROOT,filter="data")
 else:
  subprocess.run(["dpkg-deb","-x",str(dest),str(ROOT/"wordcraft")],check=True)

---
title: "LlamaCPP Build auf dem Raspberry Pi"
summary: Dokumentiert die manuellen Schritte zum erfolgreichen ARM64-Build.
updated: 2026-11-20
---

*Wie ein Kolibri über neue Blüten schwebt, erkunden wir jetzt den Build-Prozess auf dem Raspberry Pi.*

## Ausgangslage

Der erste Durchlauf des `setup_llama_cpp.sh`-Skripts hat die Quellen von **llama.cpp** eingebunden und kompiliert. Anschließend wurden die statischen Bibliotheken im Verzeichnis `third_party/llama.cpp/build/arm64` abgelegt. Dieser Leitfaden fasst die manuellen Schritte zusammen, um die erzeugten Archive zu überprüfen, ein Shared-Build anzulegen und Fluxibri samt Tests zu starten.

## Vorbereitende Checks

Vor dem eigentlichen Build empfiehlt es sich, die wichtigsten Werkzeuge zu überprüfen:

```bash
which ffmpeg
ffmpeg -version | head -n 1
which go
go version
go env GOARCH
which gcc
gcc --version | head -n 1
which ar
ar --version | head -n 1
which cmake
cmake --version | head -n 1
```

Alle Programme sollten auffindbar sein und aktuelle Versionen melden. `go version` muss mindestens **1.24** anzeigen.

## 1. Statische Bibliotheken kontrollieren

```bash
cd third_party/llama.cpp/build/arm64/install/lib
ls *.a
nm -u libggml-base.a | grep ggml_
nm -u libggml-cpu.a  | grep ggml_
nm -u libggml.a      | grep ggml_
nm -u libllama.a     | grep ggml_
```

`libllama.a` sollte keine `ggml_*`-Symbole mehr enthalten. Andernfalls können alle Archive zu einem Fat-Archive zusammengeführt werden:

```bash
ar -M <<EOF2
CREATE libllama_all.a
ADDLIB libllama.a
ADDLIB libggml.a
ADDLIB libggml-cpu.a
ADDLIB libggml-base.a
SAVE
END
EOF2
```

Dieses Kombinat ersetzt `libllama.a` beim Linken.

## 2. Shared Libraries erstellen

Wer dynamische Bibliotheken bevorzugt, kann den Build komplett ueber das Skript erledigen oder manuell CMake aufrufen.

### Variante A: Skript

```bash
scripts/setup_llama_cpp.sh --arch arm64 --shared
```

### Variante B: Manuell

```bash
cd ~/llm_local/third_party/llama.cpp
mkdir -p build/arm64-shared && cd build/arm64-shared
cmake -DCMAKE_BUILD_TYPE=Release \
      -DCMAKE_SYSTEM_PROCESSOR=arm64 \
      -DBUILD_SHARED_LIBS=ON \
      ../..
make -j$(nproc)
make install DESTDIR=~/llm_local/third_party/llama.cpp/shared_install
```

Die `.so`-Dateien liegen anschließend unter `shared_install/usr/local/lib`. Damit Go sie findet:

```bash
export LD_LIBRARY_PATH=~/llm_local/third_party/llama.cpp/shared_install/usr/local/lib:$LD_LIBRARY_PATH
export PKG_CONFIG_PATH=~/llm_local/third_party/llama.cpp/shared_install/usr/local/lib/pkgconfig:$PKG_CONFIG_PATH
```

## 3. Fluxibri auf dem Raspberry Pi bauen

```bash
cd ~/llm_local
go clean -cache -modcache
go build ./cmd/fluxibri
```

Abschließend die Tests ausführen:

```bash
go test ./...
```

Sollten Fehlermeldungen auftreten, weisen die ersten Einträge meist auf fehlende Bibliotheken oder Umgebungsvariablen hin.

## Cross-Build für AMD64

*Ein kurzer Flügelschlag wechselt die Architektur.*

Installiere zunächst das x86_64-Cross-Toolchain-Paket:

```bash
sudo apt-get install -y gcc-x86-64-linux-gnu g++-x86-64-linux-gnu
```

Danach lässt sich `llama.cpp` für AMD64 bauen:

```bash
scripts/setup_llama_cpp.sh --arch amd64
```

Die erzeugten Bibliotheken liegen unter `third_party/llama.cpp/build/amd64`. Um Fluxibri statisch für x86_64 zu kompilieren:

```bash
export PKG_CONFIG_PATH="~/llm_local/third_party/llama.cpp/build/amd64/install/lib/pkgconfig:$PKG_CONFIG_PATH"
GOARCH=amd64 go build ./cmd/fluxibri
```

Danach lassen sich auch Docker-Images bauen:
fluxibri build -p linux/amd64
## Takeaway

*Mit ruhigem Flügelschlag lassen sich die Llama-Bibliotheken unter ARM64 stabil bauen. Eine saubere Umgebung und der richtige `PKG_CONFIG_PATH` sichern den Erfolg.*

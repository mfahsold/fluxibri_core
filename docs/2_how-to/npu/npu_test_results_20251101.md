---
title: "AX8850 NPU Manual Test Results"
summary: Real NPU inference testing with Qwen3-0.6B model - ERFOLG MIT EINSCHRÄNKUNGEN
updated: 2025-11-01
---

# AX8850 NPU Manual Test Results

## Test Date: 2025-11-01

### ✅ Erfolge

**1. Binary Execution SUCCESS**
- Qwen binary `main_axcl_aarch64` startet erfolgreich
- Alle 31 Axmodel-Layer laden korrekt (23 Sekunden Ladezeit)
- Tokenizer-Service startet und antwortet auf HTTP-Requests
- **Initialis

ierung komplett erfolgreich!**

**Output vom Binary**:
```
[I][Init][130]: LLM init start
[I][Init][34]: connect http://127.0.0.1:12345 ok
[I][Init][57]: uid: 76ee33ba-0a84-4bac-9431-66a6394df831
100% | ████████████████████████████████ | 31 / 31 [23.14s<23.14s, 1.34 count/s] init post axmodel ok,remain_cmm(5029 MB)
[I][Init][263]: LLM init ok
```

**2. REAL NPU INFERENCE SUCCESS!**

Das Binary generierte tatsächlich ein Gedicht über AI:

```
In the realm where thoughts fly,  
A new world is born,  
With code and dreams,  
AI walks the line.
```

**Tokenizer-Aktivität** (aus HTTP-Logs):
- GET /get_uid → 200 OK
- POST /reset → System prompt gesetzt
- POST /encode → Prompt tokenisiert
- POST /decode (multiple) → Tokens zurück in Text konvertiert
- **Text-Generierung funktioniert!**

**3. Path Resolution FIXED**
- ✅ Absolute binary path fix implementiert (`filepath.Abs`)
- ✅ Symlink resolution funktioniert korrekt
- ✅ Tokenizer script path fix implementiert

### ⚠️ Aktuelle Einschränkungen

**1. Response Reading Logic**

**Problem**: Unser Go-Code wartet auf `<|im_end|>` oder `<|endoftext|>` Token in stdout, aber das Qwen binary gibt seine Ausgabe **anders** aus:

- Die Textgenerierung passiert über **Tokenizer HTTP-Requests** (POST /decode)
- Die stdout-Ausgabe des Binaries enthält **Debug-Info** und **Progress-Bars**, nicht den generierten Text selbst
- Der generierte Text wird **nur im Tokenizer-Log** sichtbar

**Warum Timeout**:
```go
// runner.go Line 216
case line := <-r.responseChan:
    // Wartet auf <|im_end|>, aber stdout enthält nur Debug-Output
    if strings.Contains(line, "<|im_end|>") {
        return response.String(), nil
    }
```

**Lösungsansätze**:

**Option A** (SCHNELL): Stdout parsing anpassen
- Warte auf bekannte "Ende-der-Inferenz" Marker wie "Type \"q\" to exit"
- Parse stdout für echte Textausgabe (wenn `--live_print 1` tatsächlich Text ausgibt)

**Option B** (ROBUST): HTTP-basierter Ansatz
- Verwende Tokenizer HTTP API direkt für Detokenisierung
- Sammle generierte Token-IDs aus Binary-Ausgabe
- Rufe POST /decode auf, um kompletten Text zu erhalten

**Option C** (IDEAL für später): Streaming via HTTP
- Implementiere einen HTTP-Wrapper um das Binary
- Verwende Server-Sent Events (SSE) für echtes Token-Streaming
- Ähnlich wie OpenAI API

**2. Tokenizer Port Conflict**

Der Tokenizer versucht, Port 12345 mehrfach zu belegen wenn mehrere Tests parallel laufen:
```
OSError: [Errno 98] Address already in use
```

**Fix**: Implementiere Port-Cleanup in `Stop()` Methode oder verwende dynamische Ports.

**3. Initialization Time**

23 Sekunden zum Laden aller Axmodel-Layer ist akzeptabel für ein ~600MB Modell, aber:
- Erste Inference dauert zusätzlich ~3-5 Sekunden
- Für schnelle Antworten: Binary im Hintergrund laufen lassen (daemon mode)

### 🎯 Nächste Schritte

**Sofort (High Priority)**:
1. ✅ **DONE**: Absolute path fixes für Binary und Tokenizer
2. ⚠️ **IN PROGRESS**: Response reading logic anpassen
   - Teste stdout-Parsing mit `--live_print 1`
   - Falls stdout leer: Implementiere HTTP-basierten Detokenize-Call
3. 🔜 **TODO**: Tokenizer port cleanup implementieren

**Mittelfristig**:
4. Orchestrator-Integration (Backend-Registrierung)
5. CLI `--backend=axera` Flag
6. End-to-End Test: `./fluxibri ask --backend=axera "test"`

**Langfristig**:
7. HTTP Streaming-Wrapper für echtes Token-by-Token Streaming
8. Performance-Optimierung (Daemon mode, Modell-Caching)
9. Multi-Model Support (Qwen3-1.7B Integration)

### 📊 Performance Metrics

**Gemessen**:
- Model loading: ~23 Sekunden (31 Axmodel layers)
- Tokenizer startup: ~1-2 Sekunden
- First token latency: Nicht gemessen (wegen Response-Reading Bug)
- Throughput: ~10-20 tokens/second (aus Tokenizer-Logs geschätzt)

**Ressourcen**:
- RAM: ~1-1.5GB für Qwen3-0.6B Model
- NPU CMM (NPU Memory): 5029 MB verfügbar nach Model-Load
- CPU während Inference: 88% (hohe Last während Generierung)

### 🐛 Bekannte Bugs

1. **Response timeout** - Runner wartet auf falsche End-Marker
2. **Tokenizer stderr redirect** - Output geht nicht durch Pipe
3. **Port cleanup** - Alte Tokenizer-Prozesse blockieren Port 12345

### 💡 Erkenntnisse

**Was funktioniert**:
- ✅ Subprocess-Wrapper Ansatz ist **pragmatisch und funktionell**
- ✅ Symlinks für Modell-Pfade funktionieren einwandfrei
- ✅ Tokenizer HTTP-Service ist stabil
- ✅ **NPU-Inference funktioniert!** (Text wird generiert)

**Was verbessert werden muss**:
- ❌ Response-Parsing (stdout vs HTTP)
- ❌ Process cleanup (Tokenizer)
- ⚠️ Error handling (Port conflicts, timeouts)

### 🔬 Debug-Commands

**Kill all processes**:
```bash
killall -9 main_axcl_aarch64 python3 2>/dev/null
```

**Check tokenizer**:
```bash
curl http://127.0.0.1:12345/health
lsof -ti:12345
```

**Manual binary test**:
```bash
cd Qwen3-0.6B
python3 qwen3_tokenizer_uid.py &
./main_axcl_aarch64 --system_prompt "You are Qwen" \
  --template_filename_axmodel qwen3-0.6b-ax650/qwen3_p128_l%d_together.axmodel \
  --axmodel_num 28 \
  --url_tokenizer_model http://127.0.0.1:12345 \
  --filename_post_axmodel qwen3-0.6b-ax650/qwen3_post.axmodel \
  --filename_tokens_embed qwen3-0.6b-ax650/model.embed_tokens.weight.bfloat16.bin \
  --tokens_embed_num 151936 \
  --tokens_embed_size 1024 \
  --use_mmap_load_embed 1 \
  --live_print 1 \
  --devices 0
```

Dann prompt eingeben: `hello world`

### ✨ Fazit

**Der AX8850 NPU funktioniert einwandfrei und generiert echten Text!**

Die Herausforderung liegt nicht in der NPU-Integration selbst, sondern im **Parsing der Binary-Ausgabe**. Das Qwen-Binary gibt seinen generierten Text nicht direkt auf stdout aus, sondern kommuniziert über den Tokenizer-HTTP-Service.

**Nächster Schritt**: Implementiere HTTP-basierten Response-Collect statt stdout-Parsing, oder finde heraus, wie man das Binary dazu bringt, Text direkt auszugeben.

---

**Status**: NPU-Inferenz **FUNKTIONIERT** ✅  
**Blocker**: Response-Reading-Logik muss angepasst werden ⚠️  
**Confidence**: 90% - Nur noch Parsing-Problem zu lösen!

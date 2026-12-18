# Pixel-Art Pipeline (Plan)

## Ziel
Erzeugung von hochauflösenden Pixel-Art-Bildern (2K/4K) und optionalen
Sprite-Sheet-Animationen, mit optionaler Layer-Trennung (Cutout).

## Architektur
1. **Worker** `workers/pixelart/`: SDXL + Pixel-Art-LoRA bei 1024², dann:
   - Palette-Lock (z. B. 16/32 Farben)
   - Nearest-Neighbor-Upscale auf Zielgröße (2K/4K)
   - Ausgabe PNG (verlustfrei)
- Standard für Qualität: 4096x4096 Zielgröße, 32 Farben (konfigurierbar).
  Rechenzeit ist nachrangig; Qualität und Bildgröße zählen.
2. **Powergate**: Capability `image` (bestehend) oder neuer Capability `pixelart`;
   Routing analog zu `select_image_route`. Worker wird über `model=pixelart` oder
   Channel `pixelart` adressiert.
3. **Pipeline-Helfer** `fluxibri/image_runtime.py`:
   - `palette_lock(image, n_colors)`
   - `nearest_upscale(image, target)`
   - `sprite_sheet(frames, cols, rows)`
4. **Layer-Trennung**: nach Generierung optional Cutout (BiRefNet/RMBG) →
   Subjekt, Schatten, Hintergrund als RGBA-Layer.

## Stand
- `fluxibri/pixelart.py` (Palette-Lock, Nearest-Upscale, `make_pixelart`) ist
  implementiert und getestet (`tests/session/test_pixelart.py`).
- `workers/pixelart/server.py` bedient `/v1/images/generations` mit den
  Zusatzfeldern `palette` und `target`. Die Basisgenerierung ist vorerst ein
  deterministischer Platzhalter; die echte SDXL+LoRA-Toolchain muss noch
  installiert werden. Die Nachbearbeitung ist echt.

## Verifikation
- Worker-Health `/healthz`
- Test: 1024→2048 Nearest-Upscale behält Pixelgrid
- Test: Palette-Lock reduziert Farben exakt
- End-to-End: `make ask` / image request liefert PNG

## Nicht-Ziele (jetzt)
- Sprite-Sheet-Animation (später)
- Native RGBA-Diffusion (Atlas/LiliPixel) als Alternative (später)

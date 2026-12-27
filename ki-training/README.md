# So wurden die Netze trainiert

Benötigt Python mit `torch`, `numpy` und `opencv-python`. Alle Befehle in diesem Ordner ausführen.

```bash
gcc -O3 -march=native -ffast-math -shared -fPIC stars.c -o libstars.so -lm
python3 nebel.py 600                  # Nebel und Galaxien simulieren
python3 train.py rauschen 40          # Minuten; ebenso: sterne 65, schaerfen 40
python3 echt.py /pfad/zu/bildern      # optional: echtes Kamerarauschen gewinnen
LR=4e-4 python3 train.py rauschen 25 rauschen.pt   # vorhandenes Netz weitertrainieren
python3 hintergrund.py 70              # Netz fuer den Himmelshintergrund
python3 export.py rauschen sterne schaerfen hintergrund        # Gewichte in ../ki ablegen, danach ../build.sh
```

Trainiert wurde mit simulierten Himmelsaufnahmen und dem Rauschen eigener Aufnahmen (Seestar S50). Fremde Bilder wurden nicht verwendet.

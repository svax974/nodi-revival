# Écran ST7789 320×240

L’écran physique est une synthèse de lecture : synchronisation Bitcoin, état du
mineur, température, candidats du store et première alerte. Les actions restent
dans le cockpit web pour éviter une opération sensible par erreur.

Deux agents rendent exactement la même image et lisent le même fichier
`/etc/nodi/screen.json` :

| Agent | Chemin | Dépendances | RSS observé |
| --- | --- | --- | --- |
| Go (recommandé) | `hardware/screen-agent-go` | aucune à l’exécution (binaire statique) | ~5 Mo |
| Python (historique) | `hardware/screen-agent` | Python, Pillow, numpy, spidev, RPi.GPIO | ~18 Mo |

Le paquet `ST7789` importe numpy, ce qui empêche de l’alléger côté Python : le
binaire Go supprime numpy, Pillow et l’interpréteur du boîtier.

## Prévisualiser sans matériel

Go :

```bash
make screen-preview-go   # → hardware/screen-agent/preview-go.png
```

Python :

```bash
python3 -m venv .venv-screen
.venv-screen/bin/pip install -r hardware/screen-agent/requirements-preview.txt
.venv-screen/bin/python hardware/screen-agent/screen_agent.py \
  --fixture hardware/screen-agent/fixture.json \
  --output hardware/screen-agent/preview.png
```

Le PNG doit mesurer exactement 320×240 et rester lisible à taille réelle.

## Brochage NOD-I v1 validé

Le fichier `config.example.json` reprend la configuration historique validée sur
un NOD-I v1 réel : SPI0 CS0, DC 23, reset 24 et rétroéclairage 6.
La rotation logicielle par défaut est `0`, valeur compatible avec la matrice
rectangulaire 320×240 du pilote ; utilisez `180` si le boîtier est inversé.
Les révisions matérielles peuvent différer. Vérifiez le câblage avant de lancer
le service ; le script d’installation conserve toujours un fichier
`/etc/nodi/screen.json` existant. Le contrôleur tactile ST1633I historique
n’est volontairement pas utilisé : l’écran du MVP reste en lecture seule.

## Installer l’agent Go sur le boîtier

Activez SPI dans le système. Le binaire se compile sur la station de travail
(Go 1.25+ ; le boîtier n’a pas besoin du toolchain Go) :

```bash
make screen-build                       # hardware/screen-agent-go/nodi-screen
scp -P 1222 hardware/screen-agent-go/nodi-screen \
  hardware/screen-agent-go/install.sh \
  hardware/screen-agent-go/nodi-screen-go.service \
  hardware/screen-agent-go/config.example.json srvc@BOITIER:/tmp/nodi-screen-go/
ssh -p 1222 srvc@BOITIER 'sudo /tmp/nodi-screen-go/install.sh'
```

Ou en une commande avec `./deploy.sh --with-screen`.

Le service crée un utilisateur non connecté `nodi-screen`, installe
`/opt/nodi-screen-go/nodi-screen` et un service systemd durci avec
`MemoryMax=48M`. Il ne modifie ni les partitions ni le stockage Bitcoin.

## Installer l’agent Python (historique)

```bash
sudo hardware/screen-agent/install.sh
sudoedit /etc/nodi/screen.json
sudo systemctl restart nodi-screen
sudo journalctl -u nodi-screen -f
```

## Bascule d’un agent à l’autre

Les deux units s’appellent `nodi-screen.service` et partagent
`/etc/nodi/screen.json`. Installer l’un remplace l’autre ; aucun fichier de
configuration n’est écrasé. Pour revenir au Python :

```bash
sudo hardware/screen-agent/install.sh
```

## Rendu et charge

- Les polices sont chargées une fois (`lru_cache` côté Python, cache de `font.Face`
  côté Go) au lieu d’être relues à chaque appel de texte.
- L’image 320×240 est réutilisée entre deux trames.
- Le JSON reçu est haché sans `generatedAt` : si rien n’a changé, ni le rendu ni
  le bus SPI ne sont sollicités.
- L’agent interroge l’API toutes les 15 secondes (`pollSeconds`) au lieu de 5.
  Combiné au cache de 3 s de l’API, cela divise la charge de fond par trois.

Validation réalisée sur le boîtier de référence : service sous utilisateur non
privilégié, accès par groupes `spi` et `gpio`, rendu réel 320×240 et API locale
sans secret. L’ancienne boucle d’affichage sans temporisation consommait plus de
la moitié d’un cœur.

## API consommée

`GET /api/screen` retourne un petit JSON stable. L’agent n’a besoin d’aucun
secret et ne contacte pas Bitcoin RPC directement. En cas d’échec réseau, la
dernière image reste affichée et l’erreur est envoyée au journal systemd.

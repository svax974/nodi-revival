# Écran ST7789 320×240

L’écran physique affiche la synchronisation Bitcoin, l’état du mineur, la
température, les candidats du store et la première alerte. L’agent Go propose
aussi des réglages locaux et un visage animé quand le tactile est actif.

Les deux agents partagent le rendu de synthèse et lisent le même fichier
`/etc/nodi/screen.json` :

| Agent | Chemin | Dépendances | RSS observé |
| --- | --- | --- | --- |
| Go (recommandé) | `hardware/screen-agent-go` | aucune à l’exécution (binaire statique) | ~5 Mo |
| Python (historique) | `hardware/screen-agent` | Python, Pillow, numpy, spidev, RPi.GPIO | ~18 Mo |

Le paquet `ST7789` importe numpy, ce qui empêche de l’alléger côté Python : le
binaire Go supprime numpy, Pillow et l’interpréteur du boîtier.

## Prévisualiser sans matériel

`./start_ui.sh` lance un cockpit de démonstration et un émulateur LCD
sur `http://127.0.0.1:5173/screen`. Il affiche les mêmes images que le pilote
du boîtier et convertit les clics et glissés en gestes tactiles. Les réglages
modifiés sur l’écran sont visibles dans le cockpit de démo. Voir
[le lancement sur ordinateur](../README.md#voir-le-mvp-en-2-minutes).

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
`/etc/nodi/screen.json` existant. Les clés `avatar` et `avatarDir` règlent
l’avatar de la page [Visage](FACE_SCREEN.md#avatars-disponibles) (le cockpit le
choisit ensuite) ; la clé
`avatarLink` ([activation](#activer-le-lien-avatar)) est `null` par défaut. L’agent
Python ignore ces trois clés.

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

## Activer le tactile Go

1. Vérifiez le contrôleur avec `sudo evtest`. Le ST1633I historique utilise
   I²C 10, adresse `0x55`, RESET sur GPIO 20 et INT sur GPIO 26. Si le
   contrôleur est absent, vérifiez la configuration Device Tree du boîtier,
   qui doit exposer le bus, l’adresse, la réinitialisation et l’interruption.
   Le pilote `st1232` déclare le compatible `sitronix,st1633`.
   [Pilote Linux](https://github.com/torvalds/linux/blob/master/drivers/input/touchscreen/st1232.c)
   Sur le boîtier de référence avec le noyau `6.1.0-rpi7-rpi-v8`, le pilote doit
   être compilé en module pour ce noyau. L’overlay cible
   `/soc/i2c0mux/i2c@1`, utilise le front descendant du GPIO 26 et déclare
   `touchscreen-swapped-x-y` pour passer de 240 × 320 à 320 × 240.
   Le GPIO 20 est géré par `gpio-poweroff` sur ce boîtier. L’overlay du
   tactile omet la broche de réinitialisation.
2. Testez les quatre coins avec `sudo evtest /dev/input/eventN` et vérifiez
   les événements `ABS_X`, `ABS_Y` et `BTN_TOUCH`. Utilisez
   `udevadm info --attribute-walk --name=/dev/input/eventN` pour identifier
   le parent I²C et créez `/etc/udev/rules.d/99-nodi-touch.rules`. Exemple
   pour un parent `10-0055` vérifié :

   ```udev
   SUBSYSTEM=="input", KERNEL=="event*", KERNELS=="10-0055", GROUP="nodi-screen", MODE="0660", SYMLINK+="nodi-touch"
   ```

3. Rechargez les règles avec `sudo udevadm control --reload-rules` puis
   `sudo udevadm trigger --subsystem-match=input`. Ajoutez
   `"touchDevice": "/dev/nodi-touch"` à `/etc/nodi/screen.json`.
4. Configurez le jeton avec [le script de réglages protégés](RUNBOOK.md#réglages-protégés)
   et relancez `sudo systemctl restart nodi-screen`. Vérifiez les directions
   des balayages et l’emplacement des zones tactiles sur le boîtier.

Glissez vers la droite pour avancer de Bitcoin à Mineur, Réglages et
[Visage](FACE_SCREEN.md). Glissez vers la gauche pour revenir.
L’écran coupe son rétroéclairage après cinq minutes sans interaction par défaut.
Le premier appui le rallume sur la même page. La veille est configurable de
1 à 60 minutes ou sur « Jamais ». L’agent garde un affichage classique quand
le périphérique tactile est absent ou incompatible.

## Activer le lien avatar

Le [lien avatar](AVATAR_LINK.md) laisse AICompanion piloter le visage du LCD
(état, humeur, bouche). Il est **désactivé par défaut** : sans clé `avatarLink`
(ou avec `null`), l’agent n’ouvre aucun port. Le protocole et la signature sont
décrits dans ce seul document ; voici l’activation côté boîtier.

1. Générez le secret partagé, 32 octets aléatoires en hexadécimal, lisible
   uniquement par l’utilisateur du service. La clé HMAC est le **texte** du
   fichier (les 64 caractères hexadécimaux, espaces de fin retirés), tel que
   l’application le signe :

   ```bash
   openssl rand -hex 32 | sudo tee /etc/nodi/avatar-link.secret >/dev/null
   sudo chown nodi-screen:nodi-screen /etc/nodi/avatar-link.secret
   sudo chmod 0600 /etc/nodi/avatar-link.secret
   ```

2. Ajoutez à `/etc/nodi/screen.json` l’adresse **explicite** du boîtier sur un
   réseau privé : bouclage, RFC 1918 (`192.168.x.x`, `10.x.x.x`, `172.16-31.x.x`),
   IPv6 unique-local ou lien local, ou `100.64.0.0/10` (VPN type Tailscale).
   L’agent refuse `0.0.0.0`, `::`, un hôte vide, un nom d’hôte et toute adresse
   publique :

   ```json
   "avatarLink": { "listen": "192.168.1.20:8790", "secretPath": "/etc/nodi/avatar-link.secret" }
   ```

   `127.0.0.1:8790` convient pour un essai depuis le boîtier lui-même.
3. Relancez `sudo systemctl restart nodi-screen` et lisez le journal : la ligne
   `avatar link listening on …` confirme l’ouverture, `avatar link disabled: …`
   donne la raison d’un refus (secret absent, illisible ou de moins de 32 octets,
   adresse invalide ou publique). L’agent continue de fonctionner sans le lien dans ce cas.
4. Copiez le même secret dans AICompanion (Réglages, section écran NOD-I) et
   utilisez son bouton de test.

Le pare-feu doit **n’autoriser le port que depuis le réseau local** et le boîtier
ne doit jamais être redirigé vers Internet. Le secret ne voyage pas : chaque
requête est signée, et seuls l’état, l’humeur et la pose de bouche circulent.
Pour changer le secret, régénérez le fichier, redémarrez l’agent et recopiez-le
dans l’application.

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

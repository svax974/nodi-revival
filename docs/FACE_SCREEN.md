# Visage animé du NOD-I

L’écran **Visage** est la quatrième page du LCD 320 × 240, après Réglages.
Il affiche un **avatar** au format [Avatar Pack](AVATAR_STANDARD.md), le même
que celui d’AICompanion. Le pack livré, `pole_position`, reprend le fond bleu,
les traits clairs biseautés, les yeux en larges barrettes et le nez en chevron
de l’image de référence.

- Un balayage vers la gauche revient à Réglages.
- Un appui au-dessus de la bouche change d’expression.
- Un appui dans la zone de la bouche (sous `speech.mouthTop` du pack, 165 par
  défaut) lance une courte démonstration de parole
  visuelle. Le visage garde ses yeux et ses sourcils pendant la séquence.
- En veille, le premier appui réveille l’écran. La démonstration s’arrête
  aussi lorsqu’on quitte la page.

Le visage fonctionne localement sur l’agent Go. La navigation reste disponible
en cas d’indisponibilité de l’API dès lors que le tactile est configuré.

## Accents : le signe de vie au repos

Si le pack déclare un `accent` ([règles du standard](AVATAR_STANDARD.md#5a-accents-a-brief-animation-at-rest)),
le visage au repos joue de temps en temps une brève animation : `pole_position`
cligne des yeux (`eyes` prend la variante `serene` pendant 120 ms, toutes les
3,5 à 7,5 s). Un pack sans `accent` reste immobile.

- Un accent ne tourne que sur la page Visage, écran allumé, sans démonstration
  de parole en cours et, en mode [lié](#mode-lié-à-lapplication), tant que l’état
  reçu est `idle` ou `listening`.
- Il coûte une seule minuterie et aucune trame hors accent : l’agent ne redessine
  le panneau qu’au début et à la fin de l’animation. Quitter la page, la veille,
  un changement d’expression ou la bouche qui parle l’annulent aussitôt ; le
  délai avant le suivant repart de zéro. Rien ne tourne sur une autre page ni
  pendant la veille.
- Le rendu accepte des variantes par partie : `Pack.RenderWith(dst, expression,
  pose, avatar.Overrides{"eyes": "serene"})`. Une variante identique à la
  courante donne exactement la même image que `Render`.

## Mode lié à l’application

Une application compagnon (AICompanion) peut piloter le visage par le
[lien avatar](AVATAR_LINK.md), un point d’entrée LAN signé, désactivé par défaut
(activation : [Lien avatar](HARDWARE_SCREEN.md#activer-le-lien-avatar)).
Le protocole, la signature et les codes de réponse sont décrits dans ce seul
document ; côté agent :

- l’agent est « en direct » tant qu’un message valide date de moins de 10 s. Le
  premier message ouvre la page Visage (la page quittée est mémorisée) et rallume
  l’écran ; chaque message compte comme une activité tactile, donc l’écran ne
  s’endort pas tant que l’application est connectée ;
- l’expression vient de `avatar.ResolveExpression(pack, état, humeur)` ; la pose
  de bouche du message n’est suivie que pendant l’état `speaking`, sinon `rest` ;
- un toucher sur le visage reste possible, mais le message suivant reprend la
  main ; en balayant vers une autre page, l’utilisateur n’est pas ramené au
  visage par les messages suivants ;
- après 10 s de silence l’agent revient à la page quittée (sauf si l’utilisateur
  est parti ailleurs entre-temps) et la veille normale reprend.

## Avatars disponibles

L’agent embarque les packs de `hardware/screen-agent-go/avatar/packs/` et lit
en plus le dossier `avatarDir` (par défaut `/var/lib/nodi/avatars`, rempli par
l’[installation depuis le catalogue](AVATAR_CATALOG.md) du cockpit). Quand un
même identifiant existe dans les deux, la **version la plus haute** gagne,
l’embarqué en cas d’égalité ; une copie installée invalide d’un pack embarqué est
ignorée.

**Choisir l’avatar.** Dans le cockpit, écran *Avatars*
(`/avatars`, [parcours](UX.md#avatar-flow)) : « Utiliser » enregistre le
réglage `avatar`. L’agent relit les réglages à chaque interrogation
(`pollSeconds`, 15 s par défaut) et, à chaque fois, l’empreinte du manifeste du
pack choisi : un nouveau choix, une nouvelle version installée ou un pack
supprimé s’appliquent **sans redémarrage**, expression ouverte à sa valeur par
défaut. Le réglage prime sur la clé `avatar` de la configuration, qui ne sert
que d’avatar initial tant que le cockpit n’a pas répondu.

| Réglage | Clé de `/etc/nodi/screen.json` | Option en ligne de commande |
| --- | --- | --- |
| Avatar initial (défaut `pole_position`) | `avatar` | `-avatar <id>` (fige aussi l’avatar : le réglage du cockpit ne s’applique plus) |
| Dossier de packs installés (défaut `/var/lib/nodi/avatars`) | `avatarDir` | `-avatar-dir <chemin>` |

Un pack **invalide ou non rendable** (par exemple `procedural`) ne remplace pas
l’avatar affiché : l’agent garde le visage courant et écrit la raison **une
fois** dans le journal ; une nouvelle version du dossier est retentée. Un
identifiant qui n’existe plus nulle part (pack supprimé à la main) retombe sur
`pole_position`. L’écran ne tombe jamais. Les packs `procedural` ne sont jamais
installés par le cockpit.

Le format d’un pack (manifeste, parties, expressions, bouche, grille de pixels,
règles de validation) est décrit une seule fois dans
[le standard Avatar Pack](AVATAR_STANDARD.md), copie synchronisée depuis le
dépôt AICompanion : ne la modifiez pas ici. Le LCD applique la grille de pixels
à la lettre : chaque cellule allumée devient un bloc uni, sans couleur
intermédiaire, y compris pendant la parole.

## Expressions de `pole_position`

La page s’ouvre sur `reference` (`defaultExpression`) ; un appui au-dessus de
la bouche parcourt les expressions dans l’ordre du tableau.

| Identifiant | Expression | Traits caractéristiques |
| --- | --- | --- |
| `reference` | Pose de la photo, affichée à l’ouverture de la page | Sourcils plats, paupières basses et bouche anguleuse tournée vers le bas |
| `neutral` | Neutre | Regard droit et bouche horizontale |
| `happy` | Content | Yeux et sourcils arqués, sourire large |
| `annoyed` | Énervé | Sourcils obliques, regard resserré et bouche tendue |
| `angry` | Fâché | Sourcils très inclinés et moue marquée |
| `serene` | Serein | Paupières fermées et sourire discret |

Les poses de bouche, de la plus fermée à la plus ouverte, sont `rest` (la
bouche de l’expression), `closed`, `wide`, `round` et `open`.

## Ajouter un pack

1. Créez un dossier `<id>/` contenant `avatar.json` et ses `parts/*.json`, avec
   l’identifiant du dossier égal à `id` (voir
   [la structure d’un pack](AVATAR_STANDARD.md#1-layout-of-a-pack)). Un pack
   `kind: "vector"` créé dans AICompanion se copie tel quel.
2. Placez ce dossier sous le dossier de packs de l’agent, par exemple
   `/etc/nodi/avatars/<id>/`, et renseignez
   `"avatarDir": "/etc/nodi/avatars"` et `"avatar": "<id>"` dans
   `/etc/nodi/screen.json`.
3. Choisissez-le dans le cockpit (ou relancez `sudo systemctl restart
   nodi-screen`) et vérifiez le journal : l’agent signale la raison exacte si le
   pack est refusé.

Pour distribuer le pack à tous les boîtiers, ajoutez-le au dépôt `avatar-packs`
(catalogue). Pour l’embarquer dans le binaire, il faut l’y ajouter et lancer
`tools/sync_apps.py` : les dossiers `avatar/packs/` et `avatar/standard/` de
l’agent sont des copies générées, à ne jamais modifier ici.

## Animer la bouche

L’agent choisit une pose par instant : `avatar.VisemeAt(cues, elapsed)` prend
une suite de poses avec leurs durées. La démonstration utilise une séquence
prédéfinie, sans son. En mode lié, la pose vient du message reçu (l’application
convertit le niveau de la voix avec `visemeForAmplitude`) ; une autre source de
parole peut fournir sa propre suite de poses horodatées à ce même point
d’intégration. `ResolveExpression(pack, état, humeur)`
applique les réactions du pack. Le rendu ne se rafraîchit que lorsque
l’expression ou la pose change. La valeur `mouthCurve` de chaque expression
courbe les commissures des poses de parole (formule du standard).

## Prévisualiser sur ordinateur

Depuis la racine du dépôt, ces commandes produisent les mêmes pixels que le
LCD sans ouvrir le matériel ni appeler l’API.

```bash
cd hardware/screen-agent-go
go run . -face reference -output /tmp/nodi-visage-reference.png
go run . -face happy -mouth open -output /tmp/nodi-visage-parole.png
go run . -avatar-dir /chemin/vers/mes-packs -avatar mon_pack -face neutral -output /tmp/nodi-visage-pack.png
go test ./...
```

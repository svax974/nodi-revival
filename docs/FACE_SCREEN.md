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

## Avatars disponibles

L’agent embarque les packs de `hardware/screen-agent-go/avatar/packs/` et lit
en plus, au démarrage, un dossier de packs facultatif. Le pack se choisit par
son identifiant :

| Réglage | Clé de `/etc/nodi/screen.json` | Option en ligne de commande |
| --- | --- | --- |
| Identifiant du pack (défaut `pole_position`) | `avatar` | `-avatar <id>` |
| Dossier de packs supplémentaires (défaut vide) | `avatarDir` | `-avatar-dir <chemin>` |

Une option remplace la clé de configuration. Un identifiant inconnu, un pack
invalide ou un pack `procedural` (non rendable sur le LCD) laisse un
avertissement dans le journal et l’agent affiche `pole_position` ; l’écran ne
tombe jamais. Les identifiants des packs embarqués ne peuvent pas être
remplacés depuis `avatarDir`.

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
3. Relancez `sudo systemctl restart nodi-screen` et vérifiez le journal :
   l’agent signale la raison exacte si le pack est refusé.

Pour embarquer le pack dans le binaire, il faut l’ajouter à AICompanion et
relancer `tools/sync_avatar_standard.py` : les dossiers `avatar/packs/` et
`avatar/standard/` de l’agent sont des copies générées.

## Animer la bouche

L’agent choisit une pose par instant : `avatar.VisemeAt(cues, elapsed)` prend
une suite de poses avec leurs durées. La démonstration utilise une séquence
prédéfinie, sans son. Une future source de parole peut fournir sa propre suite
de poses horodatées à ce même point d’intégration, ou convertir le niveau de la
voix avec `avatar.VisemeForAmplitude`. `ResolveExpression(pack, état, humeur)`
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

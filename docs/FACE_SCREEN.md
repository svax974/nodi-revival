# Visage animé du NOD-I

L’écran **Visage** est la quatrième page du LCD 320 × 240, après Réglages.
Il reprend le fond bleu, les traits clairs biseautés, les yeux en larges
barrettes et le nez en chevron de l’image de référence.

- Un balayage horizontal change de page.
- Un appui au-dessus de la bouche change d’expression.
- Un appui dans la zone de la bouche lance une courte démonstration de parole
  visuelle. Le visage garde ses yeux et ses sourcils pendant la séquence.
- En veille, le premier appui réveille l’écran. La démonstration s’arrête
  aussi lorsqu’on quitte la page.

Le visage fonctionne localement sur l’agent Go. La navigation reste disponible
en cas d’indisponibilité de l’API dès lors que le tactile est configuré.

## Expressions

| Identifiant | Expression | Traits caractéristiques |
| --- | --- | --- |
| `reference` | Pose de la photo, choisie à la première ouverture du visage | Sourcils plats, paupières basses et bouche anguleuse tournée vers le bas |
| `neutre` | Neutre | Regard droit et bouche horizontale |
| `content` | Content | Yeux et sourcils arqués, sourire large |
| `enerve` | Énervé | Sourcils obliques, regard resserré et bouche tendue |
| `fache` | Fâché | Sourcils très inclinés et moue marquée |
| `serein` | Serein | Paupières fermées et sourire discret |

## Sources graphiques

Les éléments sont des polygones JSON incorporés au binaire Go à la compilation.
Les coordonnées sont exprimées en pixels, depuis le coin supérieur gauche du
LCD. Les yeux et les sourcils droits sont obtenus par symétrie autour de
`x = 160`. Chaque contour se ferme automatiquement.
Le rendu final utilise une grille de 80 × 60. Chaque pixel devient un bloc
uni de 4 × 4 sur le LCD, ce qui donne des contours en escalier sans couleurs
intermédiaires, y compris pendant la parole.

| Fichier | Contenu |
| --- | --- |
| [face.json](../hardware/screen-agent-go/face/assets/face.json) | Palette, nez commun, ordre des expressions et courbure de parole |
| [brows/shapes.json](../hardware/screen-agent-go/face/assets/brows/shapes.json) | Contours des sourcils gauches par expression |
| [eyes/shapes.json](../hardware/screen-agent-go/face/assets/eyes/shapes.json) | Contours des yeux gauches par expression |
| [mouths/rest.json](../hardware/screen-agent-go/face/assets/mouths/rest.json) | Contours des bouches au repos par expression |
| [mouths/speech.json](../hardware/screen-agent-go/face/assets/mouths/speech.json) | Quatre formes de bouche pour la parole |

Pour ajouter une expression, ajoutez son identifiant à `face.json` et un
contour du même identifiant dans les trois fichiers d’expressions. Gardez
les contours de bouche sous `y = 165`, limite de la zone tactile de parole.

## Animer la bouche

Les formes `fermee`, `etiree`, `ouverte` et `ronde` correspondent à des
positions de parole. La pose `repos` reprend la bouche de l’expression
choisie. La valeur `speechCurve` module les commissures de chaque forme
pendant la parole. Une valeur négative relève les coins, une valeur positive
les abaisse.

L’agent appelle `face.MouthAt(cues, elapsed)` avec une suite de formes et leurs
durées. La démonstration utilise une séquence prédéfinie, sans son. Une future
source de parole peut fournir sa propre suite de formes horodatées à ce même
point d’intégration. Le rendu ne se rafraîchit que lorsque l’expression ou la
forme de bouche change.

## Prévisualiser sur ordinateur

Depuis la racine du dépôt, ces commandes produisent les mêmes pixels que le
LCD sans ouvrir le matériel ni appeler l’API.

```bash
cd hardware/screen-agent-go
go run . -face reference -output /tmp/nodi-visage-reference.png
go run . -face content -mouth ouverte -output /tmp/nodi-visage-parole.png
go test ./...
```

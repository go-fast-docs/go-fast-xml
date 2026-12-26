# Profile `service-public`: Service-Public.fr

For the XML of Service-Public.fr published by DILA (schema Publication 3.5): the roots `Publication` (fiches F, dossiers and themes N, guided searches) and `ServiceComplementaire` (R: forms, online services, model letters, simulators, definitions), and the index files `Arborescence`, `Menu`, `Redirections`, `DatesModImp`, `CentresDeContact`. Conditions are recorded, never evaluated: every case of every condition is extracted, in file order.

| Source | Output |
|---|---|
| `dc:title` | `Metadata.Title`, and a level 1 heading at the top of the body |
| `dc:creator`; `dc:subject`; `dc:language`; `dc:description` | `Metadata.Authors`; `Keywords`; `Language` as written (`Fr`); `Extra["description"]` (no block) |
| `dc:date` and the other `dc:*` | `Extra["dc:date"]` etc. as written (`modified 2026-11-03`); `Metadata.Modified` is not set |
| root `@ID`, `@type`, `@spUrl`, `@dateDerniereModificationImportante`, `@profilsPro`, `@statut`, `@pictogramme` | `Extra["sp.id"]`, `sp.type`, `sp.url`, `sp.date_important`, `sp.profils_pro`, `sp.status`, `sp.pictogramme` |
| `SurTitre`, `Audience`, `Canal`, `NumeroCerfa`, `AutreNumero` (of the root) | `Extra["sp.surtitre"]`, `sp.audience`, `sp.canal`, `sp.numero_cerfa`, `sp.autre_numero` |
| `FilDAriane/Niveau` | `Extra["sp.breadcrumb"]` titles joined with ` > `; `sp.breadcrumb_ids`, `sp.breadcrumb_types` |
| `Theme`, `SousThemePere`, `DossierPere/Titre` | `Extra["sp.theme"]`, `sp.theme_id`, `sp.theme_audience`, `sp.sous_theme`, `sp.sous_theme_id`, `sp.dossier`, `sp.dossier_id` |
| `Chapitre`, `SousChapitre`, `Situation`, `Cas`, `OuSAdresser`, `Definition`, `Abreviation`, `Avertissement`, `Conclusion`, `Exemple`, `PartieLibre`, `CaracteristiqueLibre`, `Question`, `Problematique`, `Branche`, `Groupe`, `QuiPeutMAider`, `SousDossier`, `SousTheme`, `IntroductionSimple` | sections; their `Titre` a heading by nesting from level 2 |
| `Cas`/`Situation` `Titre` and `TitreRiche` | heading from `TitreRiche`; the plain `Titre` in `Attrs["sp.title_plain"]` only when its text differs |
| `TitreFlottant` | a heading one level below its section's, opening no section |
| `Chapitre@numerote`, `@type`, `TitreAlternatif` | `Attrs["sp.numbered"]`, `sp.type`, `sp.title_alt` on the chapter's heading; no number is invented |
| `Paragraphe`; `Liste@type`/`Item` | `paragraph`; `list_item`, ordered (and numbered) for `numero`, every item with `Attrs["sp.list"]` = the type (`puce`, `numero`, `caseACocher`) |
| `Tableau`/`Rangée@type`/`Cellule@fusionHorizontale\|fusionVerticale`; `TitreRiche`, `Resume` | `table` (rows model) with header rows and merges; `caption` blocks before it. `Colonne` is layout: its attributes are counted in `xml.unmapped_attributes` |
| `ASavoir`, `ANoter`, `Attention`, `Rappel` | their blocks carry `Attrs["sp.box"]` = the element name; the box's `Titre` is the `Marker` of its first block |
| `MiseEnEvidence`, `Exposant`, `Indice`; `Expression`, `TermeEtranger`, `Valeur`, `Variable`, `Date` | bold, superscript, subscript spans; plain text |
| `LienExterne@URL`, `LienInterne@LienPublication`, `LienIntra@LienID` | link spans whose address is the URL or the id as written (`F2384`); a link's `commentaireLien`, the target's title shown to a reader, is a `note` of type `attribute` after the paragraph (`Attrs["attribute"]=commentaireLien`) with the link's address as a link span over its text (with `Options.Spans`), the shape go-fast-html gives an image map's areas; its `type`, `audience`, `format`, `poids`, `numerocerfa` and `langue`, values for programs, are stored `element_data` notes there (`Attrs["name"]` the attribute), which the renderers leave out. `TermeEtranger@langue` gives such an `element_data` note too: core's `Span` has no language field |
| `BlocCas@affichage`, `ListeSituations@affichage` | `Attrs["sp.case_group"]` on every block inside |
| `Condition` (in `Cas`, `Situation`, `Chapitre`, `FragmentConditionne`, `Item`, `Reference`, ...) | `Attrs["sp.condition"]` on every block inside, as an outline: `ou(estVrai(var=T10266), estIndefini(var=T10267))` |
| `Question/Choix` with `SiSelectionne`; `Branche`/`Problematique` with `SiSelectionne` | a `list_item` with `Attrs["sp.sets"]` (`affecteVrai(var=T12852), affecteFaux(var=T12853)`); on the branch's heading; `IntituleSiSelectionne`, `TitreChoix` paragraphs |
| `Reference`, `PourEnSavoirPlus`, `ServiceEnLigne`, `NoticeLiee`, `ServiceEnLigneAnnexe`, `LienExterneCommente`, `Video`, `QuestionReponse`, `FicheConnexe`, `CommentFaireSi`, `RechercheGuidee(Pere)`, `FicheLiee`, `FichePrecedente`, `FicheSuivante`, `ServiceEnLigneAlternatif`, `Fiche`, `Dossier`, `Contact` | a `list_item` whose text is the `Titre` (linked to `@URL` or the id), `Loc.Anchor` the `@ID`, `Attrs["sp.group"]` = the element name, the other attributes under `sp.*` (`sp.url`, `sp.type`, `sp.audience`, `sp.format`, `sp.poids`, `sp.numerocerfa`, ...). No heading is invented for a group. `Complement`, `Connexion`, `Introduction`, `Source` follow as paragraphs |
| `Source` | a paragraph, `Loc.Anchor` its `@ID`, `Attrs["sp.field"]="Source"` |
| `OuSAdresser`, `QuiPeutMAider` with `PivotLocal`, `RessourceWeb@URL` | section; `Attrs["sp.pivot"]` on its heading; a paragraph whose text is the URL (`Attrs["attribute"]="URL"`) |
| `Image`, `Infographie`, `ImageIllustration` | `image` block: id from `@LienPublication`, alt from `TexteDeRemplacement`; `Legende` and `Infographie/Titre` captions; `Credits`, `Description` paragraphs |
| `Public`, `Langue`, `Cout`, `Calendrier`, `Etapes`, `Documents`, ... (R files) | their blocks carry `Attrs["sp.field"]` = the element name |
| `ItemArbo`, `ItemMenu`, `DatesModImp/Item` (index files) | a `list_item` at its depth with its `Titre`, anchor `@ID`, `sp.type`, `sp.date_modified`, `sp.file`, `sp.date_important` |
| `Redirections` with `Redirection`, `RedirectionExterne` | one `table` in file order: a header row `from`, `to`, `toUrl`, `date`, `audience`, `type`, `corpus` (the profile's text, marked `Attrs["header_source"]="profile"`; the table is `Origin: native`, as every row and cell is the file's), then a row per element from its attributes (`cells`), an absent attribute an empty cell; `Attrs["attribute"]` lists the attributes. Each row has its element's place in the file in `Table.RowLocs`; the table's `Loc` covers the root element |

On the public corpus (Service-Public, 4,194 dev and 1,362 held-out files), every element has a rule: `xml.unmapped_elements` is empty on both sets. The only unmapped attributes on dev are `Colonne@largeur` and `Colonne@type` (3,558 each, column layout); held-out has 2,728 unmapped attributes in all.

Keys: `sp.*`. Tested: Publication schema 3.5 (the dev and held-out sets above); not tested: earlier schema versions.

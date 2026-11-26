package inputs

type DocumentoCreateInput struct {
	Anio             int
	Tipo             string
	Serie            string
	Politica         string
	Estado           string
	Plantilla        string
	PlantillaVersion string
	ParametrosHash   string
	ParametrosJSON   string
	SnapshotJSON     string
	UserID           int64
}

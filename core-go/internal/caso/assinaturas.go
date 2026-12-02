package caso

import (
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strings"
)

// NomeCSVAssinaturas é o arquivo gerado pelo IPED Lite (tarefa SignatureReportTask) ao lado do FileList.csv.
const NomeCSVAssinaturas = "Signatures.csv"

const esquemaAssinaturas = `
CREATE TABLE IF NOT EXISTS assinaturas(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  evidencia_id INTEGER REFERENCES evidencias(id),
  evento_id INTEGER NOT NULL DEFAULT 0,
  nivel TEXT NOT NULL,                 -- 'documento' (resumo do PDF) ou 'assinatura' (uma assinatura, subitem .p7s)
  track_id TEXT NOT NULL DEFAULT '',
  track_id_pai TEXT NOT NULL DEFAULT '',
  nome TEXT NOT NULL DEFAULT '',
  caminho TEXT NOT NULL DEFAULT '',
  md5 TEXT NOT NULL DEFAULT '',
  tipo TEXT NOT NULL DEFAULT '',       -- signature | documentTimestamp
  status TEXT NOT NULL DEFAULT '',     -- valid | invalid | unknown (pode ter mais de um valor no documento)
  detalhe_status TEXT NOT NULL DEFAULT '',
  quantidade INTEGER NOT NULL DEFAULT 0,
  data TEXT NOT NULL DEFAULT '',
  fonte_data TEXT NOT NULL DEFAULT '',
  cobre_documento_inteiro TEXT NOT NULL DEFAULT '',
  assinante TEXT NOT NULL DEFAULT '',
  cpf TEXT NOT NULL DEFAULT '',
  cnpj TEXT NOT NULL DEFAULT '',
  organizacao TEXT NOT NULL DEFAULT '',
  email TEXT NOT NULL DEFAULT '',
  subject_dn TEXT NOT NULL DEFAULT '',
  emissor_dn TEXT NOT NULL DEFAULT '',
  politicas TEXT NOT NULL DEFAULT '',
  cert_sha256 TEXT NOT NULL DEFAULT '',
  cert_inicio TEXT NOT NULL DEFAULT '',
  cert_fim TEXT NOT NULL DEFAULT '',
  carimbo_data TEXT NOT NULL DEFAULT '',
  carimbo_autoridade TEXT NOT NULL DEFAULT '',
  campo TEXT NOT NULL DEFAULT '',
  indice TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_assinaturas_status ON assinaturas(status);
CREATE INDEX IF NOT EXISTS idx_assinaturas_track ON assinaturas(track_id);
CREATE INDEX IF NOT EXISTS idx_assinaturas_cert ON assinaturas(cert_sha256);
`

// Assinatura é uma linha do relatório de assinaturas digitais.
type Assinatura struct {
	ID                    int64  `json:"id"`
	Nivel                 string `json:"nivel"`
	TrackID               string `json:"track_id"`
	TrackIDPai            string `json:"track_id_pai,omitempty"`
	Nome                  string `json:"nome"`
	Caminho               string `json:"caminho"`
	MD5                   string `json:"md5,omitempty"`
	Tipo                  string `json:"tipo,omitempty"`
	Status                string `json:"status"`
	DetalheStatus         string `json:"detalhe_status,omitempty"`
	Quantidade            int    `json:"quantidade,omitempty"`
	Data                  string `json:"data,omitempty"`
	FonteData             string `json:"fonte_data,omitempty"`
	CobreDocumentoInteiro string `json:"cobre_documento_inteiro,omitempty"`
	Assinante             string `json:"assinante,omitempty"`
	CPF                   string `json:"cpf,omitempty"`
	CNPJ                  string `json:"cnpj,omitempty"`
	Organizacao           string `json:"organizacao,omitempty"`
	Email                 string `json:"email,omitempty"`
	SubjectDN             string `json:"subject_dn,omitempty"`
	EmissorDN             string `json:"emissor_dn,omitempty"`
	Politicas             string `json:"politicas,omitempty"`
	CertSHA256            string `json:"cert_sha256,omitempty"`
	CertInicio            string `json:"cert_inicio,omitempty"`
	CertFim               string `json:"cert_fim,omitempty"`
	CarimboData           string `json:"carimbo_data,omitempty"`
	CarimboAutoridade     string `json:"carimbo_autoridade,omitempty"`
	Campo                 string `json:"campo,omitempty"`
	Indice                string `json:"indice,omitempty"`
}

// ResultadoAssinaturas resume a importação do relatório de assinaturas.
type ResultadoAssinaturas struct {
	Arquivo     string `json:"arquivo"`
	Documentos  int    `json:"documentos"`
	Assinaturas int    `json:"assinaturas"`
	Validas     int    `json:"documentos_validos"`
	Invalidas   int    `json:"documentos_invalidos"`
	Incertas    int    `json:"documentos_incertos"`
	Alteradas   int    `json:"documentos_alterados_apos_assinatura"`
}

// FiltroAssinaturas restringe a listagem de assinaturas.
type FiltroAssinaturas struct {
	Status       string // valid | invalid | unknown, comparado por valor inteiro (vazio = todos)
	Assinante    string // trecho do nome do assinante
	Documento    string // CPF ou CNPJ, com ou sem pontuação
	CertSHA256   string
	Nivel        string // documento | assinatura (vazio = todos)
	// ConteudoPosterior restringe aos documentos com conteúdo depois da última assinatura.
	ConteudoPosterior bool
	Limite       int
	Deslocamento int
}

const separadorMulti = " | "

// severidadeAssinatura traduz o status criptográfico em severidade da linha do tempo.
// O IPED só verifica a integridade (sem cadeia de certificação nem revogação), por isso
// "unknown" e "alterado após a assinatura" são apenas indícios.
func severidadeAssinatura(status, cobreTudo string) string {
	s := strings.ToLower(status)
	switch {
	case strings.Contains(s, "invalid"):
		return "alta"
	case strings.Contains(s, "unknown"):
		return "media"
	case strings.EqualFold(strings.TrimSpace(cobreTudo), "false"):
		return "media"
	default:
		return "info"
	}
}

func somenteDigitos(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ImportarAssinaturas lê o Signatures.csv do IPED Lite, grava a tabela assinaturas e cria, para cada
// documento assinado, um evento na linha do tempo (severidade conforme o status) com as entidades do
// assinante (nome, CPF, CNPJ, organização, e-mail, emissor, impressão digital do certificado).
func (c *Caso) ImportarAssinaturas(caminhoCSV string, evidenciaID int64) (*ResultadoAssinaturas, error) {
	f, err := os.Open(caminhoCSV)
	if err != nil {
		return nil, fmt.Errorf("falha ao abrir %s: %w", caminhoCSV, err)
	}
	defer f.Close()

	leitor := csv.NewReader(f)
	leitor.LazyQuotes = true
	cabecalho, err := leitor.Read()
	if err != nil {
		return nil, fmt.Errorf("falha ao ler cabeçalho de %s: %w", caminhoCSV, err)
	}
	col := make(map[string]int)
	for i, nome := range cabecalho {
		col[strings.TrimSpace(strings.TrimPrefix(nome, "\ufeff"))] = i
	}

	var linhas []Assinatura
	for {
		reg, errLer := leitor.Read()
		if errLer == io.EOF {
			break
		}
		if errLer != nil {
			continue
		}
		get := func(nome string) string {
			if i, ok := col[nome]; ok && i < len(reg) {
				return strings.TrimSpace(reg[i])
			}
			return ""
		}
		a := Assinatura{
			TrackID: get("TrackId"), TrackIDPai: get("ParentTrackId"), Nome: get("Name"), Caminho: get("Path"),
			MD5: get("MD5"), Tipo: get("Type"), Status: get("Status"), DetalheStatus: get("StatusDetail"),
			Data: get("Date"), FonteData: get("DateSource"), CobreDocumentoInteiro: get("CoversWholeDocument"),
			Assinante: get("SignerName"), CPF: get("SignerCpf"), CNPJ: get("SignerCnpj"),
			Organizacao: get("SignerOrganization"), Email: get("SignerEmail"), SubjectDN: get("SignerSubjectDN"),
			EmissorDN: get("IssuerDN"), Politicas: get("CertificatePolicies"), CertSHA256: get("SignerCertSha256"),
			CertInicio: get("CertNotBefore"), CertFim: get("CertNotAfter"), CarimboData: get("TimestampDate"),
			CarimboAutoridade: get("TimestampAuthority"), Campo: get("FieldName"), Indice: get("Index"),
		}
		fmt.Sscanf(get("Count"), "%d", &a.Quantidade)
		if a.Indice != "" {
			a.Nivel = "assinatura"
		} else {
			a.Nivel = "documento"
		}
		linhas = append(linhas, a)
	}

	// Eventos dos documentos primeiro; as assinaturas individuais penduram suas entidades no evento do documento.
	eventoPorTrack := make(map[string]int64)

	tx, err := c.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	res := &ResultadoAssinaturas{Arquivo: caminhoCSV}

	criarEvento := func(a *Assinatura) (int64, error) {
		sev := severidadeAssinatura(a.Status, a.CobreDocumentoInteiro)
		var desc string
		if a.Nivel == "documento" {
			desc = fmt.Sprintf("Documento assinado digitalmente: %s", a.Nome)
			if a.Quantidade > 0 {
				desc += fmt.Sprintf(" (%d assinatura(s))", a.Quantidade)
			}
		} else {
			desc = fmt.Sprintf("Assinatura digital #%s de %s", a.Indice, a.Nome)
		}
		if a.Status != "" {
			desc += " | status: " + a.Status
		}
		if a.DetalheStatus != "" {
			desc += " (" + a.DetalheStatus + ")"
		}
		if a.Assinante != "" {
			desc += " | assinante: " + a.Assinante
		}
		if strings.EqualFold(a.CobreDocumentoInteiro, "false") {
			desc += " | há conteúdo após a assinatura (atualização incremental)"
		}
		origem := a.TrackID
		r, err := tx.Exec(`INSERT INTO eventos(evidencia_id, data, fonte, descricao, severidade, origem_local) VALUES(?,?,?,?,?,?)`,
			evidenciaID, a.Data, "Assinatura digital", desc, sev, origem)
		if err != nil {
			return 0, err
		}
		return r.LastInsertId()
	}

	entidade := func(eventoID int64, tipo, valor string) {
		for _, v := range strings.Split(valor, separadorMulti) {
			v = strings.TrimSpace(v)
			if v != "" {
				tx.Exec(`INSERT INTO entidades(evento_id, tipo, valor) VALUES(?,?,?)`, eventoID, tipo, v)
			}
		}
	}

	entidadesDe := func(eventoID int64, a *Assinatura) {
		entidade(eventoID, "assinante", a.Assinante)
		entidade(eventoID, "cpf", a.CPF)
		entidade(eventoID, "cnpj", a.CNPJ)
		entidade(eventoID, "organizacao", a.Organizacao)
		entidade(eventoID, "email", a.Email)
		entidade(eventoID, "emissor_certificado", a.EmissorDN)
		entidade(eventoID, "certificado_sha256", a.CertSHA256)
	}

	// 1ª passada: documentos
	for i := range linhas {
		a := &linhas[i]
		if a.Nivel != "documento" {
			continue
		}
		id, err := criarEvento(a)
		if err != nil {
			return nil, err
		}
		a.ID = id
		eventoPorTrack[a.TrackID] = id
		entidadesDe(id, a)
		res.Documentos++
		s := strings.ToLower(a.Status)
		switch {
		case strings.Contains(s, "invalid"):
			res.Invalidas++
		case strings.Contains(s, "unknown"):
			res.Incertas++
		case strings.Contains(s, "valid"):
			res.Validas++
		}
		if strings.EqualFold(a.CobreDocumentoInteiro, "false") {
			res.Alteradas++
		}
	}
	// 2ª passada: assinaturas individuais
	for i := range linhas {
		a := &linhas[i]
		if a.Nivel != "assinatura" {
			continue
		}
		res.Assinaturas++
		if ev, ok := eventoPorTrack[a.TrackIDPai]; ok {
			// uma assinatura inválida precisa aparecer nos alertas mesmo que o resumo do documento a esconda
			if strings.Contains(strings.ToLower(a.Status), "invalid") {
				id, err := criarEvento(a)
				if err != nil {
					return nil, err
				}
				a.ID = id
				entidadesDe(id, a)
			} else {
				a.ID = ev
				entidadesDe(ev, a)
			}
			continue
		}
		id, err := criarEvento(a)
		if err != nil {
			return nil, err
		}
		a.ID = id
		entidadesDe(id, a)
	}

	for i := range linhas {
		a := &linhas[i]
		if _, err := tx.Exec(`INSERT INTO assinaturas(evidencia_id, evento_id, nivel, track_id, track_id_pai, nome, caminho, md5, tipo,
			status, detalhe_status, quantidade, data, fonte_data, cobre_documento_inteiro, assinante, cpf, cnpj, organizacao, email,
			subject_dn, emissor_dn, politicas, cert_sha256, cert_inicio, cert_fim, carimbo_data, carimbo_autoridade, campo, indice)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			evidenciaID, a.ID, a.Nivel, a.TrackID, a.TrackIDPai, a.Nome, a.Caminho, a.MD5, a.Tipo,
			a.Status, a.DetalheStatus, a.Quantidade, a.Data, a.FonteData, a.CobreDocumentoInteiro, a.Assinante, a.CPF, a.CNPJ,
			a.Organizacao, a.Email, a.SubjectDN, a.EmissorDN, a.Politicas, a.CertSHA256, a.CertInicio, a.CertFim,
			a.CarimboData, a.CarimboAutoridade, a.Campo, a.Indice); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("falha ao confirmar gravação das assinaturas: %w", err)
	}

	c.Custodia.Registrar("assinaturas_importadas", fmt.Sprintf("Arquivo: %s | Documentos: %d | Assinaturas: %d | Inválidos: %d | Incertos: %d | Alterados após assinatura: %d",
		caminhoCSV, res.Documentos, res.Assinaturas, res.Invalidas, res.Incertas, res.Alteradas))
	return res, nil
}

// ListarAssinaturas devolve as assinaturas que atendem ao filtro e o total sem paginação.
func (c *Caso) ListarAssinaturas(f FiltroAssinaturas) ([]Assinatura, int, error) {
	var onde []string
	var args []interface{}
	if f.Status != "" {
		// o campo guarda um conjunto ("valid | invalid"): um LIKE simples faria "valid" casar com "invalid"
		onde = append(onde, "(' | ' || LOWER(status) || ' | ') LIKE ?")
		args = append(args, "%"+separadorMulti+strings.ToLower(strings.TrimSpace(f.Status))+separadorMulti+"%")
	}
	if f.Assinante != "" {
		onde = append(onde, "LOWER(assinante) LIKE ?")
		args = append(args, "%"+strings.ToLower(f.Assinante)+"%")
	}
	if f.Documento != "" {
		d := somenteDigitos(f.Documento)
		onde = append(onde, "(REPLACE(REPLACE(REPLACE(cpf,'.',''),'-',''),'/','') LIKE ? OR REPLACE(REPLACE(REPLACE(cnpj,'.',''),'-',''),'/','') LIKE ?)")
		args = append(args, "%"+d+"%", "%"+d+"%")
	}
	if f.CertSHA256 != "" {
		onde = append(onde, "LOWER(cert_sha256) LIKE ?")
		args = append(args, "%"+strings.ToLower(f.CertSHA256)+"%")
	}
	if f.Nivel != "" {
		onde = append(onde, "nivel = ?")
		args = append(args, f.Nivel)
	}
	if f.ConteudoPosterior {
		// "false | true" é o normal de várias assinaturas em sequência: só "false" indica conteúdo sem assinatura no fim
		onde = append(onde, "nivel = 'documento' AND LOWER(TRIM(cobre_documento_inteiro)) = 'false'")
	}
	filtro := ""
	if len(onde) > 0 {
		filtro = " WHERE " + strings.Join(onde, " AND ")
	}

	var total int
	if err := c.DB.QueryRow("SELECT COUNT(*) FROM assinaturas"+filtro, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	limite := f.Limite
	if limite <= 0 {
		limite = 50
	}
	if limite > 500 {
		limite = 500
	}
	consulta := `SELECT id, nivel, track_id, track_id_pai, nome, caminho, md5, tipo, status, detalhe_status, quantidade, data, fonte_data,
		cobre_documento_inteiro, assinante, cpf, cnpj, organizacao, email, subject_dn, emissor_dn, politicas, cert_sha256,
		cert_inicio, cert_fim, carimbo_data, carimbo_autoridade, campo, indice
		FROM assinaturas` + filtro + ` ORDER BY nivel, id LIMIT ? OFFSET ?`
	rows, err := c.DB.Query(consulta, append(args, limite, f.Deslocamento)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var saida []Assinatura
	for rows.Next() {
		var a Assinatura
		if err := rows.Scan(&a.ID, &a.Nivel, &a.TrackID, &a.TrackIDPai, &a.Nome, &a.Caminho, &a.MD5, &a.Tipo, &a.Status, &a.DetalheStatus,
			&a.Quantidade, &a.Data, &a.FonteData, &a.CobreDocumentoInteiro, &a.Assinante, &a.CPF, &a.CNPJ, &a.Organizacao, &a.Email,
			&a.SubjectDN, &a.EmissorDN, &a.Politicas, &a.CertSHA256, &a.CertInicio, &a.CertFim, &a.CarimboData, &a.CarimboAutoridade,
			&a.Campo, &a.Indice); err != nil {
			return nil, 0, err
		}
		saida = append(saida, a)
	}
	return saida, total, rows.Err()
}

// garantirEsquemaAssinaturas cria a tabela em casos criados antes dela existir.
func garantirEsquemaAssinaturas(db *sql.DB) error {
	_, err := db.Exec(esquemaAssinaturas)
	return err
}

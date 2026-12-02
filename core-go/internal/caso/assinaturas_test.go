package caso

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const cabecalhoAssinaturas = "\xEF\xBB\xBF" + `TrackId,ParentTrackId,Name,Path,MD5,Type,Status,StatusDetail,Count,Date,DateSource,CoversWholeDocument,SignerName,SignerCpf,SignerCnpj,SignerOrganization,SignerEmail,SignerSubjectDN,IssuerDN,CertificatePolicies,SignerCertSha256,CertNotBefore,CertNotAfter,TimestampDate,TimestampAuthority,FieldName,Index` + "\r\n"

// duas assinaturas num contrato (uma válida e uma inválida), um PDF com atualização incremental após assinar
// e um PDF cuja única assinatura é válida.
const linhasAssinaturas = `"t1","","contrato.pdf","casos/contrato.pdf","AAAA","signature","valid | invalid","","2","2026-01-10T10:00:00Z | 2026-01-11T09:00:00Z","/M","true","Maria Silva | João Souza","123.456.789-09","","","maria@exemplo.com","CN=Maria Silva","CN=AC Teste","2.16.76.1.2.1.1","cert-maria","","","","","",""` + "\r\n" +
	`"t1s0","t1","contrato.pdf.sig0.p7s","casos/contrato.pdf>>sig0","","signature","valid","","","2026-01-10T10:00:00Z","/M","true","Maria Silva","123.456.789-09","","","maria@exemplo.com","CN=Maria Silva","CN=AC Teste","2.16.76.1.2.1.1","cert-maria","","","","","Signature1","0"` + "\r\n" +
	`"t1s1","t1","contrato.pdf.sig1.p7s","casos/contrato.pdf>>sig1","","signature","invalid","conteúdo assinado foi alterado","","2026-01-11T09:00:00Z","/M","true","João Souza","","12.345.678/0001-95","Empresa X","","CN=João Souza","CN=AC Teste","","cert-joao","","","","","Signature2","1"` + "\r\n" +
	`"t2","","aditivo.pdf","casos/aditivo.pdf","BBBB","signature","valid","","1","2026-02-01T08:00:00Z","/M","false","Maria Silva","123.456.789-09","","","","CN=Maria Silva","CN=AC Teste","","cert-maria","","","","","",""` + "\r\n" +
	`"t3","","ata.pdf","casos/ata.pdf","CCCC","signature","unknown","certificado do assinante ausente","1","2026-03-01T08:00:00Z","/M","true","","","","","","","","","","","","","","",""` + "\r\n"

func novoCasoComAssinaturas(t *testing.T) (*Caso, string) {
	t.Helper()
	tmp := t.TempDir()
	c, err := Novo(filepath.Join(tmp, "caso"), "Caso Assinaturas", "Perito")
	if err != nil {
		t.Fatalf("falha ao criar caso: %v", err)
	}
	t.Cleanup(func() { c.Fechar() })
	csvPath := filepath.Join(tmp, NomeCSVAssinaturas)
	if err := os.WriteFile(csvPath, []byte(cabecalhoAssinaturas+linhasAssinaturas), 0644); err != nil {
		t.Fatal(err)
	}
	return c, csvPath
}

func TestImportarAssinaturas(t *testing.T) {
	c, csvPath := novoCasoComAssinaturas(t)

	res, err := c.ImportarAssinaturas(csvPath, 1)
	if err != nil {
		t.Fatalf("falha ao importar: %v", err)
	}
	if res.Documentos != 3 || res.Assinaturas != 2 {
		t.Fatalf("esperava 3 documentos e 2 assinaturas, obteve %+v", res)
	}
	if res.Invalidas != 1 || res.Incertas != 1 || res.Validas != 1 || res.Alteradas != 1 {
		t.Fatalf("contagens inesperadas: %+v", res)
	}

	// o documento com assinatura inválida e o PDF incerto aparecem como alertas; o inválido como 'alta'
	altas, err := c.BuscarAlertas("alta", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(altas) != 2 { // resumo do contrato (valid | invalid) + a assinatura inválida individual
		t.Fatalf("esperava 2 alertas altos, obteve %d: %+v", len(altas), altas)
	}
	medias, _ := c.BuscarAlertas("media", 10)
	if len(medias) != 2 { // aditivo (alterado após assinar) + ata (incerta)
		t.Fatalf("esperava 2 alertas médios, obteve %d: %+v", len(medias), medias)
	}

	// entidades do assinante correlacionadas
	ents, err := c.BuscarEntidades("cpf", "123.456.789-09", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) == 0 {
		t.Fatal("esperava entidades de CPF correlacionadas")
	}
	cnpj, _ := c.BuscarEntidades("cnpj", "12.345.678/0001-95", 20)
	if len(cnpj) == 0 {
		t.Fatal("esperava entidade de CNPJ")
	}
	multi, _ := c.BuscarEntidades("assinante", "João Souza", 20)
	if len(multi) == 0 {
		t.Fatal("valores múltiplos devem virar entidades separadas")
	}
}

func TestListarAssinaturasFiltros(t *testing.T) {
	c, csvPath := novoCasoComAssinaturas(t)
	if _, err := c.ImportarAssinaturas(csvPath, 1); err != nil {
		t.Fatal(err)
	}

	casos := []struct {
		nome   string
		filtro FiltroAssinaturas
		total  int
	}{
		{"todas", FiltroAssinaturas{}, 5},
		{"somente documentos", FiltroAssinaturas{Nivel: "documento"}, 3},
		{"somente assinaturas", FiltroAssinaturas{Nivel: "assinatura"}, 2},
		{"inválidas", FiltroAssinaturas{Status: "invalid"}, 2},
		{"incertas", FiltroAssinaturas{Status: "unknown"}, 1},
		{"válidas não incluem inválidas", FiltroAssinaturas{Status: "valid"}, 3},
		{"conteúdo após a assinatura", FiltroAssinaturas{ConteudoPosterior: true}, 1},
		{"CPF sem pontuação", FiltroAssinaturas{Documento: "12345678909"}, 3},
		{"CNPJ com pontuação", FiltroAssinaturas{Documento: "12.345.678/0001-95"}, 1},
		{"assinante", FiltroAssinaturas{Assinante: "joão"}, 2},
		{"mesmo certificado", FiltroAssinaturas{CertSHA256: "cert-maria"}, 3},
	}
	for _, tc := range casos {
		lista, total, err := c.ListarAssinaturas(tc.filtro)
		if err != nil {
			t.Fatalf("%s: %v", tc.nome, err)
		}
		if total != tc.total {
			t.Errorf("%s: esperava total %d, obteve %d (%d linhas)", tc.nome, tc.total, total, len(lista))
		}
	}

	lista, total, _ := c.ListarAssinaturas(FiltroAssinaturas{Limite: 2})
	if total != 5 || len(lista) != 2 {
		t.Fatalf("paginação: total=%d linhas=%d", total, len(lista))
	}
	lista2, _, _ := c.ListarAssinaturas(FiltroAssinaturas{Limite: 2, Deslocamento: 2})
	if len(lista2) != 2 || lista2[0].ID == lista[0].ID {
		t.Fatalf("o deslocamento deveria trazer outras linhas")
	}
}

func TestImportarCasoIPEDIncluiAssinaturas(t *testing.T) {
	tmp := t.TempDir()
	dirIPED := filepath.Join(tmp, "saida")
	os.MkdirAll(dirIPED, 0755)
	fileList := "\xEF\xBB\xBF" + `"Name","Link","Size","Extension","Bookmark","Category","MD5","SHA1","Deleted","Carved","Accessed","Modified","Created","Path","TrackId"` + "\r\n" +
		`"contrato.pdf","","1000","pdf","","PDF Documents","AAAA","","false","false","","2026-01-10T10:00:00Z","","casos/contrato.pdf","t1"` + "\r\n"
	os.WriteFile(filepath.Join(dirIPED, "FileList.csv"), []byte(fileList), 0644)
	os.WriteFile(filepath.Join(dirIPED, NomeCSVAssinaturas), []byte(cabecalhoAssinaturas+linhasAssinaturas), 0644)

	c, err := Novo(filepath.Join(tmp, "caso"), "Caso", "Perito")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Fechar()

	res, err := c.ImportarCasoIPED(dirIPED, 1)
	if err != nil {
		t.Fatal(err)
	}
	if res.Assinaturas == nil || res.Assinaturas.Documentos != 3 {
		t.Fatalf("a importação do caso deveria trazer as assinaturas: %+v", res.Assinaturas)
	}

	// o FileList.csv do IPED começa com BOM: o nome do arquivo não pode se perder
	eventos, total, _ := c.BuscarEventos("contrato.pdf", 10, 0)
	if total == 0 || !strings.Contains(eventos[0].Descricao, "contrato.pdf") {
		t.Fatalf("o nome do item deveria constar na descrição mesmo com BOM: %+v", eventos)
	}
}

func TestImportarAssinaturasArquivoAusente(t *testing.T) {
	c, _ := novoCasoComAssinaturas(t)
	if _, err := c.ImportarAssinaturas(filepath.Join(t.TempDir(), "nao-existe.csv"), 1); err == nil {
		t.Fatal("esperava erro para arquivo ausente")
	}
}

func TestSeveridadeAssinatura(t *testing.T) {
	casos := map[[2]string]string{
		{"valid", "true"}:           "info",
		{"valid", "false"}:          "media",
		{"valid | invalid", "true"}: "alta",
		{"unknown", ""}:             "media",
		{"", ""}:                    "info",
	}
	for in, esperado := range casos {
		if got := severidadeAssinatura(in[0], in[1]); got != esperado {
			t.Errorf("severidadeAssinatura(%q,%q)=%q, esperado %q", in[0], in[1], got, esperado)
		}
	}
}

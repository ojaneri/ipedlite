package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ojaneri/ipedlite/core-go/internal/caso"
)

func TestServidorWebEndpoints(t *testing.T) {
	tmpDir := t.TempDir()
	pastaCaso := filepath.Join(tmpDir, "caso-web-test")

	c, err := caso.Novo(pastaCaso, "Operacao Web Test", "Perito Web")
	if err != nil {
		t.Fatalf("falha ao criar caso: %v", err)
	}
	defer c.Fechar()

	// Adiciona uma evidência
	arqEv := filepath.Join(tmpDir, "evidencia.raw")
	os.WriteFile(arqEv, []byte("RAW_FORENSIC_DATA_SAMPLE"), 0644)
	ev, err := c.AdicionarEvidencia(arqEv, true)
	if err != nil {
		t.Fatalf("falha ao adicionar evidencia: %v", err)
	}

	// Adiciona evento e entidade
	evtID, err := c.InserirEvento(ev.ID, "2026-11-02T12:00:00Z", "hayabusa", "Alerta de Mimikatz em memória", "critica", "EventID:4688")
	if err != nil {
		t.Fatalf("falha ao inserir evento: %v", err)
	}
	if err := c.InserirEntidade(evtID, "ip", "10.0.0.5"); err != nil {
		t.Fatalf("falha ao inserir entidade: %v", err)
	}

	servidor := NovoServidor(c, 0)
	ts := httptest.NewServer(servidor.Handler())
	defer ts.Close()

	// 1. Testa página estática /
	resHome, err := http.Get(ts.URL + "/")
	if err != nil || resHome.StatusCode != http.StatusOK {
		t.Fatalf("falha ao acessar /: err=%v, code=%d", err, resHome.StatusCode)
	}

	// 2. Testa /api/status
	resStatus, err := http.Get(ts.URL + "/api/status")
	if err != nil || resStatus.StatusCode != http.StatusOK {
		t.Fatalf("falha ao acessar /api/status: %v", err)
	}
	var dataStatus map[string]interface{}
	json.NewDecoder(resStatus.Body).Decode(&dataStatus)
	if dataStatus["case_name"] != "Operacao Web Test" || dataStatus["custody_valid"] != true {
		t.Fatalf("status incorreto: %+v", dataStatus)
	}

	// 3. Testa /api/evidencias
	resEv, err := http.Get(ts.URL + "/api/evidencias")
	if err != nil || resEv.StatusCode != http.StatusOK {
		t.Fatalf("falha ao acessar /api/evidencias: %v", err)
	}
	var dataEv map[string]interface{}
	json.NewDecoder(resEv.Body).Decode(&dataEv)
	if int(dataEv["total"].(float64)) != 1 {
		t.Fatalf("esperava 1 evidencia, obteve: %+v", dataEv)
	}

	// 4. Testa /api/eventos
	resEventos, err := http.Get(ts.URL + "/api/eventos?query=Mimikatz")
	if err != nil || resEventos.StatusCode != http.StatusOK {
		t.Fatalf("falha ao acessar /api/eventos: %v", err)
	}
	var dataEventos map[string]interface{}
	json.NewDecoder(resEventos.Body).Decode(&dataEventos)
	if int(dataEventos["total_hits"].(float64)) != 1 {
		t.Fatalf("esperava 1 evento retornado, obteve: %+v", dataEventos)
	}

	// 5. Testa /api/alertas
	resAlertas, err := http.Get(ts.URL + "/api/alertas?severidade=critica")
	if err != nil || resAlertas.StatusCode != http.StatusOK {
		t.Fatalf("falha ao acessar /api/alertas: %v", err)
	}
	var dataAlertas map[string]interface{}
	json.NewDecoder(resAlertas.Body).Decode(&dataAlertas)
	if int(dataAlertas["total"].(float64)) != 1 {
		t.Fatalf("esperava 1 alerta crítico, obteve: %+v", dataAlertas)
	}

	// 6. Testa /api/entidades
	resEntidades, err := http.Get(ts.URL + "/api/entidades?type=ip&query=10.0.0")
	if err != nil || resEntidades.StatusCode != http.StatusOK {
		t.Fatalf("falha ao acessar /api/entidades: %v", err)
	}
	var dataEntidades map[string]interface{}
	json.NewDecoder(resEntidades.Body).Decode(&dataEntidades)
	if int(dataEntidades["total"].(float64)) != 1 {
		t.Fatalf("esperava 1 entidade IP encontrada, obteve: %+v", dataEntidades)
	}

	// 7. Testa /api/custodia
	resCustodia, err := http.Get(ts.URL + "/api/custodia")
	if err != nil || resCustodia.StatusCode != http.StatusOK {
		t.Fatalf("falha ao acessar /api/custodia: %v", err)
	}
	var dataCustodia map[string]interface{}
	json.NewDecoder(resCustodia.Body).Decode(&dataCustodia)
	if dataCustodia["valid"] != true || int(dataCustodia["total_steps"].(float64)) < 2 {
		t.Fatalf("custódia inconsistente: %+v", dataCustodia)
	}

	// 8. Testa POST /api/marcacoes
	payloadMarcacao := `{"evidence_id": 1, "item_id": 10, "bookmark": "Artefato Malicioso", "note": "Mimikatz detectado"}`
	resPostMarc, err := http.Post(ts.URL+"/api/marcacoes", "application/json", bytes.NewBufferString(payloadMarcacao))
	if err != nil || resPostMarc.StatusCode != http.StatusOK {
		t.Fatalf("falha ao postar marcacao: %v", err)
	}

	// 9. Testa GET /api/marcacoes
	resGetMarc, err := http.Get(ts.URL + "/api/marcacoes")
	if err != nil || resGetMarc.StatusCode != http.StatusOK {
		t.Fatalf("falha ao listar marcacoes: %v", err)
	}
	var dataMarc map[string]interface{}
	json.NewDecoder(resGetMarc.Body).Decode(&dataMarc)
	if int(dataMarc["total"].(float64)) != 1 {
		t.Fatalf("esperava 1 marcacao listada, obteve: %+v", dataMarc)
	}
}

func TestServidorWebAssinaturas(t *testing.T) {
	tmpDir := t.TempDir()
	c, err := caso.Novo(filepath.Join(tmpDir, "caso"), "Assinaturas Web", "Perito Web")
	if err != nil {
		t.Fatalf("falha ao criar caso: %v", err)
	}
	defer c.Fechar()

	ts := httptest.NewServer(NovoServidor(c, 0).Handler())
	defer ts.Close()

	consultar := func(parametros string) (int, []interface{}) {
		t.Helper()
		res, err := http.Get(ts.URL + "/api/assinaturas" + parametros)
		if err != nil || res.StatusCode != http.StatusOK {
			t.Fatalf("falha em /api/assinaturas%s: %v", parametros, err)
		}
		defer res.Body.Close()
		var dados struct {
			Total      int           `json:"total"`
			Signatures []interface{} `json:"signatures"`
		}
		if err := json.NewDecoder(res.Body).Decode(&dados); err != nil {
			t.Fatal(err)
		}
		return dados.Total, dados.Signatures
	}

	// caso sem assinaturas: lista vazia, nunca null
	if total, lista := consultar(""); total != 0 || lista == nil {
		t.Fatalf("esperava lista vazia, obteve total=%d lista=%v", total, lista)
	}

	csv := `TrackId,Name,Status,Count,CoversWholeDocument,SignerName,SignerCpf,Index
t1,integro.pdf,valid,1,true,Maria Silva,123.456.789-09,
t2,violado.pdf,invalid,1,true,Maria Silva,123.456.789-09,
t3,acrescido.pdf,valid,1,false,Maria Silva,123.456.789-09,
`
	arquivo := filepath.Join(tmpDir, caso.NomeCSVAssinaturas)
	if err := os.WriteFile(arquivo, []byte(csv), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ImportarAssinaturas(arquivo, 1); err != nil {
		t.Fatal(err)
	}

	for parametros, esperado := range map[string]int{
		"":                          3,
		"?status=valid":             2,
		"?status=invalid":           1,
		"?posterior=true":           1,
		"?documento=12345678909":    3,
		"?nivel=assinatura":         0,
		"?assinante=maria&offset=2": 3,
	} {
		if total, _ := consultar(parametros); total != esperado {
			t.Errorf("%q: esperava total %d, obteve %d", parametros, esperado, total)
		}
	}
	if _, lista := consultar("?limit=2&offset=2"); len(lista) != 1 {
		t.Errorf("paginação: esperava 1 linha na segunda página, obteve %d", len(lista))
	}

	res, err := http.Post(ts.URL+"/api/assinaturas", "application/json", nil)
	if err != nil || res.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST deveria ser recusado: %v", err)
	}
}

func TestServidorWebRecusaOutrasOrigens(t *testing.T) {
	c, err := caso.Novo(filepath.Join(t.TempDir(), "caso"), "Origem", "Perito")
	if err != nil {
		t.Fatalf("falha ao criar caso: %v", err)
	}
	defer c.Fechar()
	h := NovoServidor(c, 0).Handler()

	casos := []struct {
		nome, metodo, host, origem string
		status                     int
	}{
		{"loopback", "GET", "127.0.0.1:8080", "", 200},
		{"localhost", "GET", "localhost:8080", "", 200},
		{"localhost sem porta", "GET", "LocalHost", "", 200},
		{"loopback IPv6", "GET", "[::1]:8080", "", 200},
		{"DNS rebinding", "GET", "atacante.example:8080", "", 403},
		{"nome que imita o local", "GET", "localhost.atacante.example", "", 403},
		{"IP da rede", "GET", "192.168.0.10:8080", "", 403},
		{"host vazio", "GET", "", "", 403},
		{"POST do proprio painel", "POST", "127.0.0.1:8080", "http://127.0.0.1:8080", 200},
		{"POST sem navegador", "POST", "127.0.0.1:8080", "", 200},
		{"POST de outro site", "POST", "127.0.0.1:8080", "http://atacante.example", 403},
		{"POST de outra porta local", "POST", "127.0.0.1:8080", "http://127.0.0.1:3000", 403},
		{"POST de origem opaca", "POST", "127.0.0.1:8080", "null", 403},
	}
	for _, tc := range casos {
		caminho, corpo := "/api/status", ""
		if tc.metodo == "POST" {
			caminho, corpo = "/api/marcacoes", `{"evidence_id": 1, "item_id": 1, "bookmark": "x", "note": ""}`
		}
		req := httptest.NewRequest(tc.metodo, caminho, bytes.NewBufferString(corpo))
		req.Host = tc.host
		if tc.origem != "" {
			req.Header.Set("Origin", tc.origem)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Errorf("%s: esperava %d, obteve %d (%s)", tc.nome, tc.status, rec.Code, rec.Body.String())
		}
	}

	// só os POSTs aceitos (do próprio painel e sem navegador) podem ter gravado
	marcacoes, err := c.ListarMarcacoes()
	if err != nil {
		t.Fatal(err)
	}
	if len(marcacoes) != 2 {
		t.Fatalf("pedidos recusados não podem gravar no caso: esperava 2 marcações, obteve %d", len(marcacoes))
	}
}

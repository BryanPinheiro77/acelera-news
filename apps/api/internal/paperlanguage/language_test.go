package paperlanguage

import (
	"strings"
	"testing"
)

func TestDetectLanguageNeedsAClearWinner(t *testing.T) {
	for text, want := range map[string]string{
		"We propose a method for the detection of anomalies in the logs of distributed systems. The approach is evaluated on three datasets and it outperforms the baselines that are used in practice.":                                            "en",
		"Este trabalho propõe um método para a detecção de anomalias em registros de sistemas distribuídos. A abordagem é avaliada em três conjuntos de dados e supera os métodos que são usados na prática, com resultados mais estáveis.":         "pt",
		"Este trabajo propone un método para la detección de anomalías en los registros de sistemas distribuidos. El enfoque se evalúa con tres conjuntos de datos y supera a los métodos que se usan en la práctica, con resultados más estables.": "es",
		"Transformers": "und",
		"LLM agents, RAG, GPU kernels: benchmarks.": "und",
	} {
		if got := Detect(text); got != want {
			t.Fatalf("%q: got %s want %s", text[:20], got, want)
		}
	}
}

func TestDetectLanguageAbstainsOnWeakOrMixedEvidence(t *testing.T) {
	for _, text := range []string{
		"", strings.Repeat("the ", 100),
		strings.Repeat("the and of ", 30),
		"the of and to in is that for el los las que para con una del",
		"Nous proposons une méthode pour détecter les anomalies dans les systèmes distribués. Les résultats montrent une amélioration significative.",
		"本研究では分散システムの異常検出手法を提案する。実験結果は既存の手法よりも優れている。",
	} {
		if got := Detect(text); got != "und" {
			t.Errorf("weak or mixed evidence %q: got %s", text, got)
		}
	}
}

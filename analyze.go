package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/above-the-garage/spwnn"
)

// pairStat counts the letter pairs in one word, including the _ start and end markers
type pairStat struct {
	word                      string
	total, distinct, repeated int
	topPair                   string
	topCount                  int
}

func pairStats(word string) pairStat {
	padded := "_" + word + "_"
	counts := map[string]int{}
	var order []string
	for i := 0; i < len(padded)-1; i++ {
		pair := padded[i : i+2]
		if counts[pair] == 0 {
			order = append(order, pair)
		}
		counts[pair]++
	}
	s := pairStat{word: word, total: len(padded) - 1, distinct: len(counts)}
	s.repeated = s.total - s.distinct
	for _, pair := range order {
		if counts[pair] > s.topCount {
			s.topPair, s.topCount = pair, counts[pair]
		}
	}
	return s
}

func (s pairStat) ratio() float64 {
	return float64(s.repeated) / float64(s.total)
}

// writeStats writes pair stats for every dictionary word, most repeated pairs first
func writeStats(dict *spwnn.SpwnnDictionary, w io.Writer) {
	var stats []pairStat
	for _, word := range dict.Words() {
		stats = append(stats, pairStats(strings.Trim(word, "_")))
	}
	sort.SliceStable(stats, func(i, j int) bool {
		if stats[i].repeated != stats[j].repeated {
			return stats[i].repeated > stats[j].repeated
		}
		return stats[i].ratio() > stats[j].ratio()
	})
	fmt.Fprintln(w, "word\tlen\ttotal_pairs\tdistinct\trepeated\tratio\ttop_pair\ttop_count")
	for _, s := range stats {
		fmt.Fprintf(w, "%s\t%d\t%d\t%d\t%d\t%.3f\t%s\t%d\n",
			s.word, len(s.word), s.total, s.distinct, s.repeated, s.ratio(), s.topPair, s.topCount)
	}
}

// outcome is how a word fared against itself: unique, tied, beaten or empty
type outcome struct {
	class string
	n     int
	score float64
	top   string // first few winners, comma separated
}

func classify(word string, results []spwnn.SpwnnResult) outcome {
	o := outcome{n: len(results)}
	var winners []string
	for i, result := range results {
		if i == 8 {
			winners = append(winners, "...")
			break
		}
		winners = append(winners, strings.Trim(result.Word, "_"))
	}
	o.top = strings.Join(winners, ",")
	if len(results) > 0 {
		o.score = results[0].Score
	}
	switch {
	case len(results) == 0:
		o.class = "empty"
	case !wordPresent("_"+word+"_", results):
		o.class = "beaten"
	case len(results) == 1:
		o.class = "unique"
	default:
		o.class = "tied"
	}
	return o
}

// readWordList reads one word per line, skipping blank lines
func readWordList(filename string) ([]string, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var words []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		word := strings.Trim(spwnn.RemoveSpaces(scanner.Text()), "_")
		if word != "" {
			words = append(words, word)
		}
	}
	return words, scanner.Err()
}

// writeCheck corrects each word with all four scoring and length combinations
func writeCheck(dict *spwnn.SpwnnDictionary, words []string, w io.Writer) {
	fmt.Fprintln(w, "word\trepeated\tscoring\tlength\tclass\tn_results\tscore\tresults")
	for _, word := range words {
		repeated := pairStats(word).repeated
		for _, scoringName := range []string{"capped", "original"} {
			for _, lengthName := range []string{"same", "any"} {
				sc, _ := parseScoring(scoringName)
				lm, _ := parseLength(lengthName)
				results, _ := spwnn.CorrectSpelling(dict, word, lm, sc)
				o := classify(word, results)
				fmt.Fprintf(w, "%s\t%d\t%s\t%s\t%s\t%d\t%.4f\t%s\n",
					word, repeated, scoringName, lengthName, o.class, o.n, o.score, o.top)
			}
		}
	}
}

// selfTestTSV corrects every dictionary word in parallel and writes one line per word
func selfTestTSV(words []string, w io.Writer) {
	start := time.Now()
	outcomes := make([]outcome, len(words))
	next := make(chan int)
	var wg sync.WaitGroup
	for k := 0; k < runtime.GOMAXPROCS(0); k++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dict := getDict()
			for i := range next {
				word := strings.Trim(words[i], "_")
				results, _ := spwnn.CorrectSpelling(dict, word, lengthMatch, scoring)
				outcomes[i] = classify(word, results)
			}
			releaseDict(dict)
		}()
	}
	for i := range words {
		next <- i
	}
	close(next)
	wg.Wait()
	elapsed := time.Since(start)

	counts := map[string]int{}
	fmt.Fprintln(w, "word\trepeated\tclass\tn_results\tresults")
	for i, o := range outcomes {
		word := strings.Trim(words[i], "_")
		fmt.Fprintf(w, "%s\t%d\t%s\t%d\t%s\n", word, pairStats(word).repeated, o.class, o.n, o.top)
		counts[o.class]++
	}
	fmt.Printf("Self-test: %d words; unique %d, tied %d, beaten %d, empty %d\n",
		len(words), counts["unique"], counts["tied"], counts["beaten"], counts["empty"])
	fmt.Printf("Elapsed time %s; GOMAXPROCS %d\n", elapsed, runtime.GOMAXPROCS(0))
}

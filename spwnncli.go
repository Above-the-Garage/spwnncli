/*
Package main - spwnncli
*/
package main

import (
	"bufio"
	"flag"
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

func wordPresent(word string, results []spwnn.SpwnnResult) bool {
	for _, result := range results {
		if result.Word == word {
			return true
		}
	}
	return false
}

func percentage(val float64) int {
	return int(val * 100)
}

func printResults(word string, results []spwnn.SpwnnResult) {
	for _, result := range results {
		fmt.Printf("  %d%%\t%d\t%s\n", percentage(result.Score), result.LenDiff, result.Word)
	}
}

//
// Parallel version of benchmarking code
//

var (
	mu           sync.Mutex
	dicts        []*spwnn.SpwnnDictionary
	dictFilename string
	scoring      spwnn.PairScoring
	lengthMatch  spwnn.LengthMatch
)

// Manage a set of dictionaries, growing the list on demand
func getDict() *spwnn.SpwnnDictionary {
	mu.Lock()
	defer mu.Unlock()
	for i, dict := range dicts {
		if dict != nil {
			res := dict
			// Unlink to make it inaccessible
			// Go routine will add it back when done
			dicts[i] = nil
			return res
		}
	}
	newDict := spwnn.ReadDictionary(dictFilename)
	return newDict
}

func releaseDict(dict *spwnn.SpwnnDictionary) {
	mu.Lock()
	defer mu.Unlock()
	for i, d := range dicts {
		if d == nil {
			dicts[i] = dict
			return
		}
	}
	// All full, must have created a new dictionary, save for reuse
	dicts = append(dicts, dict)
}

var tokens = make(chan int, runtime.GOMAXPROCS(0))

func goCorrectSpelling(word string, noisy bool) {
	//start := time.Now()

	dict := getDict()
	correctedWords, _ := spwnn.CorrectSpelling(dict, word, lengthMatch, scoring)

	if len(correctedWords) != 1 {
		fmt.Printf("Parallel validation:  '%s' could be '%v'\n", word, correctedWords)
	}

	// Let next go routine run
	releaseDict(dict)
	<-tokens
}

func benchmarkParallel(words []string, input string, noisy bool) {
	letters := spwnn.RemoveSpaces(input)
	if len(letters) == 0 {
		letters = "abcdefghijklmnopqrstuvwxyz"
	}
	fmt.Printf("Letters = '%s'; noisy = %v\n", letters, noisy)

	start := time.Now()

	for _, word := range words {
		testLetterIndex := 0
		if word[0] == '_' {
			testLetterIndex++
		}
		testLetter := fmt.Sprintf("%c", word[testLetterIndex])
		if strings.ContainsAny(testLetter, letters) {
			tokens <- len(tokens)
			go goCorrectSpelling(word, noisy)
		}
	}

	// Wait for all go routines to complete (this may be considered bad form!)
	for len(tokens) > 0 {
		time.Sleep(10 * time.Millisecond)
	}
	elapsed := time.Since(start)

	fmt.Printf("Elapsed time %s; GOMAXPROCS %d\n", elapsed, runtime.GOMAXPROCS(0))
}

func handleCommand(dict *spwnn.SpwnnDictionary, input string) {
	if len(input) == 0 {
		fmt.Printf("Say what?\n")
		return
	}

	cmd := input[0]
	input = strings.TrimSpace(input[1:])

	switch {

	case cmd == 'e', cmd == 'q':
		fmt.Printf("Bye!\n")
		os.Exit(0)

	case cmd == 'g':
		benchmarkParallel(dict.Words(), input, true)

	case cmd == 'm':
		maxSize := spwnn.MaxIndexSize(dict)
		fmt.Printf("max index = %d\n", maxSize)

	case cmd == 'p':
		spwnn.PrintNeuron(dict, input)

	case cmd == 's':
		spwnn.PrintIndexSizes(dict)

	default:
		fmt.Printf("say what?\n")
	}
}

// flagWasSet reports whether the named flag was given on the command line
func flagWasSet(name string) bool {
	set := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})
	return set
}

func prompt() {
	fmt.Printf("\nCommand or word: ")
}

// A misspelling that should correct to one dictionary word.
type misspellingCase struct {
	typo     string
	expected string
}

// Typos whose only best match is the intended word.
// Dropped letters, extra letters, and swapped letters are all represented.
func misspellingCases() []misspellingCase {
	return []misspellingCase{
		{"ontemplation", "contemplation"},
		{"templation", "contemplation"},
		{"conteplation", "contemplation"},
		{"contemplationn", "contemplation"},
		{"seperate", "separate"},
		{"occassion", "occasion"},
		{"occurence", "occurrence"},
		{"accomodate", "accommodate"},
		{"necesary", "necessary"},
		{"enviroment", "environment"},
		{"goverment", "government"},
		{"tommorow", "tomorrow"},
		{"begining", "beginning"},
		{"calender", "calendar"},
		{"arguement", "argument"},
		{"experiance", "experience"},
		{"libary", "library"},
		{"mispell", "misspell"},
		{"writting", "writing"},
		{"suprise", "surprise"},
	}
}

// checkMisspellings reports typos that do not correct to exactly the intended word.
func checkMisspellings(dict *spwnn.SpwnnDictionary) int {
	cases := misspellingCases()
	failed := 0
	fmt.Printf("Misspellings that should correct to one word:\n")
	for _, c := range cases {
		want := "_" + c.expected + "_"
		results, _ := spwnn.CorrectSpelling(dict, c.typo, spwnn.AnyLength, scoring)
		if len(results) == 1 && results[0].Word == want {
			fmt.Printf("  ok    %s -> %s  %d%%\n", c.typo, results[0].Word, percentage(results[0].Score))
			continue
		}
		failed++
		fmt.Printf("  FAIL  %s expected %s\n", c.typo, want)
		printResults(c.typo, results)
	}
	fmt.Printf("Misspellings: %d checked, %d failed\n", len(cases), failed)
	return failed
}

// crayCrayCases are horribly misspelled words that still find the intended word.
func crayCrayCases() []misspellingCase {
	return []misspellingCase{
		{"anthropolojikal", "anthropological"},
		{"sirkumstanses", "circumstances"},
		{"sirkumferense", "circumference"},
		{"enntrepranoor", "entrepreneur"},
		{"ekspeeriense", "experience"},
		{"kommunikashun", "communication"},
		{"rekomendashun", "recommendation"},
		{"mathamatishun", "mathematician"},
		{"konshusness", "consciousness"},
		{"enviromint", "environment"},
		{"intelijense", "intelligence"},
		{"shedjule", "schedule"},
		{"restront", "restraint"},
		{"prawnunseeashun", "pronunciation"},
	}
}

// runCrayCray shows how each horrible misspelling fares: "only" when the
// intended word is the single winner, "tie" when it shares the top score,
// and "miss" when it is not among the winners.
func runCrayCray(dict *spwnn.SpwnnDictionary) {
	fmt.Printf("Horrible misspellings:\n")
	for _, c := range crayCrayCases() {
		want := "_" + c.expected + "_"
		results, _ := spwnn.CorrectSpelling(dict, c.typo, lengthMatch, scoring)
		status := "miss"
		if wordPresent(want, results) {
			status = "tie"
			if len(results) == 1 {
				status = "only"
			}
		}
		fmt.Printf("  %-5s %s -> %s\n", status, c.typo, want)
		printResults(c.typo, results)
	}
}

// classHelp explains the class column in the -check and -test -out TSV
const classHelp = `
TSV class values for -check and -test -out:
  unique  the word itself is the only best match
  tied    the word shares the best score with other words
  beaten  the word is not among the best matches
  empty   no matches at all
`

// usageError prints the error followed by the full help, then exits
func usageError(err error) {
	fmt.Fprintf(os.Stderr, "Error: %v\n\n", err)
	flag.Usage()
	os.Exit(2)
}

func main() {

	wordToCorrect := flag.String("word", "", "correct one word and exit; without -word, -test, -craycray, -stats or -check, reads words interactively from stdin")
	dictFlag := flag.String("dict", "knownWords.txt", "dictionary file to use")
	lengthFlag := flag.String("length", "any", "'any' keeps best matches of any length; 'same' keeps only those the same length as -word")
	scoringFlag := flag.String("scoring", "capped", "'capped' credits each letter pair at most as often as the dictionary word has it; 'original' credits every repeat")
	crayCrayFlag := flag.Bool("craycray", false, "run a set of horribly misspelled words and show what each one finds")
	testFlag := flag.Bool("test", false, "run self-test on -dict: each word should correct to itself (uses -length same unless -length is given)")
	statsFlag := flag.Bool("stats", false, "write letter-pair stats for every -dict word as TSV, most repeated pairs first\n(columns: word, len, total_pairs, distinct, repeated, ratio, top_pair, top_count)")
	checkFlag := flag.String("check", "", "correct each word in `FILE` (one per line) with all four combinations of -scoring capped/original and -length same/any, and write TSV\n(columns: word, repeated, scoring, length, class, n_results, score, results)")
	outFlag := flag.String("out", "", "with -stats or -check, write the TSV to `FILE` instead of stdout;\nwith -test, also write one TSV line per dictionary word to FILE\n(columns: word, repeated, class, n_results, results)")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage of spwnncli:\n")
		flag.PrintDefaults()
		fmt.Fprint(flag.CommandLine.Output(), classHelp)
	}
	flag.Parse()

	if flag.NArg() > 0 {
		usageError(fmt.Errorf("unexpected argument %q", flag.Arg(0)))
	}
	var err error
	scoring, err = parseScoring(*scoringFlag)
	if err != nil {
		usageError(err)
	}
	lengthMatch, err = parseLength(*lengthFlag)
	if err != nil {
		usageError(err)
	}
	if *outFlag != "" && !*testFlag && !*statsFlag && *checkFlag == "" {
		usageError(fmt.Errorf("-out needs -stats, -check or -test"))
	}
	if _, err := os.Stat(*dictFlag); err != nil {
		usageError(err)
	}
	var checkWords []string
	if *checkFlag != "" {
		checkWords, err = readWordList(*checkFlag)
		if err != nil {
			usageError(err)
		}
	}
	// The self-test expects exactly one winner per word, so it has always
	// kept only same-length words; do that unless -length was given.
	if *testFlag && !flagWasSet("length") {
		lengthMatch = spwnn.SameLength
		*lengthFlag = "same"
	}

	// TSV output: stdout unless -out is given; then progress lines go to stderr
	var out io.Writer = os.Stdout
	var info io.Writer = os.Stdout
	var outFile *os.File
	var buffered *bufio.Writer
	if *outFlag != "" {
		outFile, err = os.Create(*outFlag)
		if err != nil {
			usageError(err)
		}
		buffered = bufio.NewWriter(outFile)
		out = buffered
	} else if *statsFlag || *checkFlag != "" {
		info = os.Stderr
	}

	if *checkFlag == "" {
		fmt.Fprintf(info, "Pair scoring: %s; length match: %s\n", *scoringFlag, *lengthFlag)
	}

	dictFilename = *dictFlag
	loadStart := time.Now()
	dict := spwnn.ReadDictionary(dictFilename)
	fmt.Fprintf(info, "%d words in dictionary, loaded in %v\n", dict.WordCount(), time.Since(loadStart).Round(time.Millisecond))

	if *crayCrayFlag {
		runCrayCray(dict)
		os.Exit(0)
	}

	// finish flushes and closes the -out file, then exits
	finish := func(code int) {
		if buffered != nil {
			buffered.Flush()
			outFile.Close()
		}
		os.Exit(code)
	}

	if *statsFlag {
		writeStats(dict, out)
		finish(0)
	}

	if *checkFlag != "" {
		writeCheck(dict, checkWords, out)
		finish(0)
	}

	if *testFlag {
		failed := checkMisspellings(dict)
		if *outFlag != "" {
			selfTestTSV(dict.Words(), out)
		} else {
			benchmarkParallel(dict.Words(), "", true)
		}
		if failed != 0 {
			finish(1)
		}
		finish(0)
	}

	if len(*wordToCorrect) != 0 {
		correctedWords, _ := spwnn.CorrectSpelling(dict, *wordToCorrect, lengthMatch, scoring)
		printResults(*wordToCorrect, correctedWords)
		os.Exit(0)
	}

	scanner := bufio.NewScanner(os.Stdin)
	prompt()
	for scanner.Scan() {
		var input string
		input = scanner.Text()
		if len(input) != 0 {
			if input[0] == '-' {
				handleCommand(dict, input[1:])
			} else {
				correctedWords, wordsTouched := spwnn.CorrectSpelling(dict, input, lengthMatch, scoring)
				printResults(input, correctedWords)
				fmt.Printf("Words Touched = %d%%\n", percentage(float64(wordsTouched)/float64(dict.WordCount())))
			}
		}
		prompt()
	}
	os.Exit(0)
}

// parseScoring converts the -scoring flag text to a spwnn.PairScoring
func parseScoring(name string) (spwnn.PairScoring, error) {
	switch name {
	case "capped":
		return spwnn.CappedPairs, nil
	case "original":
		return spwnn.OriginalPairs, nil
	}
	return spwnn.CappedPairs, fmt.Errorf("unknown scoring %q (want capped or original)", name)
}

// parseLength converts the -length flag text to a spwnn.LengthMatch
func parseLength(name string) (spwnn.LengthMatch, error) {
	switch name {
	case "any":
		return spwnn.AnyLength, nil
	case "same":
		return spwnn.SameLength, nil
	}
	return spwnn.AnyLength, fmt.Errorf("unknown length %q (want any or same)", name)
}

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

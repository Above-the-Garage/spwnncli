# spwnncli

Spwnncli uses the spwnn library next door in the repo to let you play with the spwnn algorihm interactively.

Here are the commands:

* Just enter a word and it will print the results and some data
* -e or -q
  * exit the program
* -g \<optional letters\>
  * run the verification on all words that start with \<optional letters\>, or leave it blank and do entire alphabet
* -m
  * print the maximum size of a neural chain
* -p xy
  * print all the words associated with the neuron rooted at the two letters provided
* -s
  print out the size of all the neurons

  

## Analysis options

These write tab-separated (TSV) output, to stdout unless `-out FILE` is given:

* -stats
  * letter-pair stats for every `-dict` word, most repeated pairs first (columns: word, len, total_pairs, distinct, repeated, ratio, top_pair, top_count)
* -check FILE
  * correct each word in FILE (one per line) with all four combinations of `-scoring capped|original` and `-length same|any` (columns: word, repeated, scoring, length, class, n_results, score, results)
* -test -out FILE
  * the usual self-test, plus one line per dictionary word in FILE (columns: word, repeated, class, n_results, results) and a count of each class; without `-out`, `-test` works as before

The class column is one of:

* unique - the word itself is the only best match
* tied - the word shares the best score with other words
* beaten - the word is not among the best matches
* empty - no matches at all

Run `spwnncli -h` for all flags and their accepted values.

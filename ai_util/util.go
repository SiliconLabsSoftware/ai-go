package ai_util

import (
	"bufio"
	"fmt"
	"os"
	"github.com/SiliconLabsSoftware/ai-go/ai_llm"
	"strings"

	"github.com/tidwall/gjson"
)

func PrintPrompt(prompt string) {
	fmt.Println("=======> Prompt:\n\n" + prompt)
}

func PrintEmbeddingData(emb *ai_llm.GaspEmb, showNumbers bool) {
	if emb == nil {
		fmt.Println("Nil data.")
	} else {
		fmt.Printf("Server: %s\nModel: %s\nFile: %s\nVector size: %d\nHash: %s:\nTime: %v\n", emb.Server, emb.Model, emb.RelativePath, len(emb.Embeddings), emb.Hash, emb.CalculationTime)
		if showNumbers {
			for i, e := range emb.Embeddings {
				fmt.Printf("  %d: %f\n", i, e)
			}
		}
	}
}

func PrintEmbeddings(sc ai_llm.LlmContext, embs []float64) {
	for _, embedding := range embs {
		fmt.Println(embedding)
	}
}

func PrintResponse(sc ai_llm.LlmContext, response *gjson.Result, envelope bool) {
	r := ExtractResponses(response)
	for i, choice := range r {
		if envelope {
			fmt.Printf("=======> Answer %d from server '%s', model '%s'::\n\n%s\n\n<=======\n", i, sc.ServerUrl(""), sc.LanguageModel(), choice.String())
		} else {
			if choice.String() == "```" {
				continue
			}
			fmt.Printf("%s\n", choice.String())
		}
	}
	if envelope && len(r) == 0 {
		fmt.Printf("=======> RAW Answer from server '%s', model '%s':\n\n%v\n\n<=======\n",
			sc.ServerUrl(""), sc.LanguageModel(), response.Get("@pretty:{\"sortKeys\":true}"))
	}
}

func SplitLines(s string) []string {
	var lines []string
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	return lines
}

func ExtractResponses(response *gjson.Result) []gjson.Result {
	if response == nil {
		return nil
	}
	return response.Get("choices.#.message.content").Array()
}

func ExtractFullResponse(response *gjson.Result) string {
	resp := ""
	resps := ExtractResponses(response)
	for _, choice := range resps {
		resp = resp + "\n" + choice.String()
	}
	return resp
}

func ModifySingleFile(sc ai_llm.LlmContext, file string, instruction string) (*gjson.Result, error) {
	content, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	prompt := "Please look at the the following code:\n\n " + string(content) + "\nI would like you to perform a change on this file, to satisfy the following instruction:\n\n" + instruction +
		"\n\nPlease provide an answer, which will contain the new content of the file."
	return sc.Completion(prompt)
}

func ModifyMultipleFiles(sc ai_llm.LlmContext, files []string, instruction string) (*gjson.Result, error) {
	prompt := ""
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		prompt += "Content of file " + files[0] + ":```\n" + string(content) + "\n```\n\n"
	}
	prompt += "I would like you to perform a change on these files, to satisfy the following instruction:\n\n" + instruction +
		"\n\nPlease provide an answer, which will contain the new content of the files. Each content should be prefixed with the name of the file that it belongs to, and the content should be enclosed in triple backticks. For example:\n\nfile1.txt\n```<new content>```\n\nfile2.txt\n```<new content>```"
	return sc.Completion(prompt)
}

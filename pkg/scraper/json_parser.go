package scraper

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"

	"github.com/AllanRaphael173554/protondb-reporter/pkg/models"
)

/* json unmarshal vs json.Decoder
need to rework this in the future
*/

func FilterReportsByGameID(reader io.Reader, gameID string) ([]models.Report, string, error) {

	decoder := json.NewDecoder(reader)

	token, err := decoder.Token()
	if err != nil {
		return nil, "", err
	}
	if delimiter, ok := token.(json.Delim); !ok || delimiter != '[' {
		return nil, "", fmt.Errorf("expected JSON array, got %v", token)
	}

	var filteredReports []models.Report
	var gameTitle string

	for decoder.More() {
		var rawReport map[string]interface{}

		if err := decoder.Decode(&rawReport); err != nil {
			return nil, "", fmt.Errorf("decode report: %w", err)
		}

		report, matches := parseReport(rawReport, gameID)
		if !matches {
			continue
		}

		filteredReports = append(filteredReports, report)
		if gameTitle == "" {
			gameTitle = report.AppTitle
		}
	}

	if _, err := decoder.Token(); err != nil {
		return nil, "", err
	}
	return filteredReports, gameTitle, nil

	/* this needs to be reworked

	err := json.Unmarshal(jsonData, &rawReports)
	if err != nil {
		return nil, "", err
	}

	fmt.Println("Parsing Reports for " + gameID)

	for _, rawReport := range rawReports {
		report := rawReport.(map[string]interface{})
		app := report["app"].(map[string]interface{})
		steam := app["steam"].(map[string]interface{})

		// converts anything to string
		// always returns a string or empty if no matches for data type i feel like this will cause issues if protonDB changes the data type
		// this issue is present to all var that uses toString function
		appId := toString(steam["appId"])

		if appId == gameID {
			title := toString(app["title"])
			responses := report["responses"].(map[string]interface{})
			verdict := toString(responses["verdict"])
			verdictOob := toString(responses["verdictOob"])
			variant := toString(responses["variant"])
			customProtonVersion := toString(responses["customProtonVersion"])
			installs := toString(responses["installs"])
			isImpactedByAntiCheat := toString(responses["isImpactedByAntiCheat"])
			OS := toString(report["systemInfo"].(map[string]interface{})["os"])

			if variant == "older" {
				if legacyVer := toString(responses["protonVersion"]); legacyVer != "" {
					variant = legacyVer
				}
			} else if variant == "notListed" {
				if notes, ok := responses["notes"].(map[string]interface{}); ok {
					if notListedVar := toString(notes["variant"]); notListedVar != "" {
						variant = notListedVar
					}
				}
			} else if variant == "ge" {
				if customVer := toString(responses["customProtonVersion"]); customVer != "" {
					variant = customVer
				}
			}

			filteredReport := models.Report{
				AppTitle:            title,
				Installs:            installs,
				ProtonVersion:       variant,
				CustomProtonVersion: customProtonVersion,
				Verdict:             verdict,
				VerdictOutOfTheBox:  verdictOob,
				OperatingSystem:     OS,
				ImpactedByAntiCheat: stringToBool(isImpactedByAntiCheat),
			}
			filteredReports = append(filteredReports, filteredReport)

			gameTitle = title
		}
	}

	// to do about this new change
	if len(filteredReports) == 0 {
		return filteredReports, "", nil
	}

	fmt.Println("Finished parsing reports for " + gameID)
	return filteredReports, gameTitle, nil
	*/
}

func parseReport(rawReport map[string]interface{}, gameID string) (models.Report, bool) {

	app, ok := rawReport["app"].(map[string]interface{})
	if !ok {
		return models.Report{}, false
	}

	steam, ok := app["steam"].(map[string]interface{})
	if !ok {
		return models.Report{}, false
	}

	if toString(steam["appId"]) != gameID {
		return models.Report{}, false
	}

	responses, ok := rawReport["responses"].(map[string]interface{})
	if !ok {
		return models.Report{}, false
	}

	systemInfo, _ := rawReport["systemInfo"].(map[string]interface{})

	title := toString(app["title"])
	variant := resolveVariant(responses)

	return models.Report{
		AppTitle:            title,
		Installs:            toString(responses["installs"]),
		ProtonVersion:       variant,
		CustomProtonVersion: toString(responses["customProtonVersion"]),
		Verdict:             toString(responses["verdict"]),
		VerdictOutOfTheBox:  toString(responses["verdictOob"]),
		OperatingSystem:     toString(systemInfo["os"]),
		ImpactedByAntiCheat: stringToBool(toString(responses["isImpactedByAntiCheat"])),
	}, true

}

/*
Messy Notes about ProtonDB JSON Structure and Variants
the variant field can have the following values:

 	"official": the user report uses the the Steam recommended proton version, this shows up when the user reported
	that the variant of proton that they used is "The one Steam recommends by default"
	"experimental": the user report uses experimental proton version, this shows up when the user reported
	that the variant of proton that they used is "Forced Experimental"
	"ge": the user report is a custom protonGE version, this shows up when the user reported in the website
	that the variant of proton that they used is "Glorious Eggroll (GE), and the version of this can be found in the "customProtonVersion" field
	"older": the user report switched to an older version of proton, this shows up when the user reported in the website
	that the variant of proton that they used is "Switched to an older version", and the version of this can be found in the "protonVersion" field
	"native": the user report uses native linux version of the game, this shows up when the user reported in the website
	that the variant of proton that they used is "Native. No Proton."
	"notListed": the user report uses a custom version of proton, this shows up when the user reported
	in the website that the variant of proton that they used is "Not Listed", and the version or name of this custom proton
	can be found in the "notes" field then "variant" field which is inside the notes field

	Notes:
	NotListed has a free text field for the user to input the name of the custom proton version they are using
	a user could mistype or have different capitalization for the name of the custom proton which may lead to
	having the same named custom proton version but separated because of capitalization once a report is generated

	Older has a free text field for the user input to type manual proton version
	in the website if they selected in the "Which version are you using?" drop box and selected "Not Listed" option this text box shows up
	it is unclear where the value of this field is stored in the JSON


	It seems that older reports does not have "variant" field but instead uses the "protonVersion" field
	which has different values, the "variant" field contains "official" if a report selected "The one Steam recommends by default"
	the "protonVersion" field contains "Default" as value but unknown which option it is at the website, assuming it's "the one steam recommends by default"
	then they are the same
	and checking on sample via the DB, maybe it was around 2022 - 2023 they updated the JSON Structure
	2020-03	Default	1
	2020-09	Default	1
	2021-05	Default	1
	2021-06	5.0-10	1
	2022-01	Default	1
	2022-10	experimental	1
	2022-12	official	1
	2025-01	official	1
	2025-11	experimental	1

	variant "official" and variant "experimental" does not show the version of proton that the user is using in the JSON file
	and variant "experimental" only happens if option selected in website is "Forced Experimental" and seeing in a report it shows as "Proton Experiemental"
	you can technically see the version of variant "official" if there is a singular report in a game and you search it to verify
	from my observation when a report in JSON is variant "official" the proton version showed at the website is usually the latest Proton version at the time of the report

	Legacy older reports that uses "Silver", "Gold", "Platinum", "Borked", and "Bronze" as user verdicts are not counted

*/

// no switch cases for Variant official, Experimental or default(Legacy)
/*
Version 1 observation of Proton JSON Field reports
JSON Structure of Proton Variants

ProtonDB website choices and observed JSON fields:

    Website choice                         JSON fields                         Resolved value
    The one Steam recommends by default    variant: "official"                 "official"
    Forced Experimental                    variant: "experimental"             "experimental"
    Glorious Eggroll (GE)                  variant: "ge", customProtonVersion  customProtonVersion
    Switched to an older version           variant: "older", protonVersion     protonVersion
    Not Listed                             variant: "notListed", notes.variant notes.variant
    Native. No Proton.                     variant: "native"                   "native"

Notes:
the "older" version value is stored in protonVersion
the GE version is storedin customProtonVersion
choosing "Not Listed" allows a custom version name stored in notes.variant
these names may be entered or represented differently so capitalization and spelling can vary
For example "proton-SLR" and "proton-slr" remain distinct strings and may split counts even when both are
readable as the same tool


the Variants "official" and "experimental" are choices from the website, not exact Proton builds
the JSON samples and JSON data do not provide their exact build
manual checks of report pages show different builds for "official" reports from different dates
assuming it often matches the build Steam recommended at report time (current issue Proton Stable in steam is 11.0-3 while latest report in protonDB Website i see is Proton 10.0-3 this Nov 29 26 in game 1172470)
this suggests "official" may refer to the latest recommended build but that is an observation


Legacy reports store "Default" in protonVersion and omit variant current
reports store "official" in variant these occur in separate reports and may
represent the same website choice, that connection is speculative only the sample
data suggests a JSON structure changed around 2022-2023, but does not confirm
when or why it happened the original investigation notes above preserve the
sample dates and counts


The "older" and "notListed" version fields may contain user-entered names
Capitalization or spelling differences, such as "proton-SLR" and "proton-slr",
remain distinct values and can split counts, though each value remains readable.


Legacy older reports that uses "Silver", "Gold", "Platinum", "Borked", and "Bronze" as user verdicts are not counted

*/

func resolveVariant(responses map[string]interface{}) string {
	variant := toString(responses["variant"])

	switch variant {
	case "older":
		if value := toString(responses["protonVersion"]); value != "" {
			return value
		}
	case "notListed":
		notes, _ := responses["notes"].(map[string]interface{})
		if value := toString(notes["variant"]); value != "" {
			return value
		}
	case "ge":
		if value := toString(responses["customProtonVersion"]); value != "" {
			return value
		}
	}

	return variant
}

func stringToBool(s string) bool {
	if s == "yes" {
		return true
	}
	return false
}

func toString(value interface{}) string {

	switch v := value.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatInt(int64(v), 10)
	default:
		return ""
	}

}

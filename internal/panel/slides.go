package panel

// newsSlides are the slides of What's new, see welcome.go. Only those of the newest
// release are here: what came before is in the changelog.
var newsSlides = []NewsSlide{
	{Icon: "usage", Title: "More PHP where it is needed", Text: "hostQ sees when visitors of a website have to wait for PHP, and when all websites together may use more memory than the server has.",
		Points: []string{"The page Performance shows better limits, and one button uses them", "Nothing changes until you press it", "If you want, hostQ does it at night. This is off until you turn it on", "Your database is never touched"},
		Href:   "/performance", Button: "Open Performance"},
	{Icon: "cache", Title: "Hints about caching", Text: "The overview of a WordPress website now tells you when something about its cache is missing or off.",
		Points: []string{"One button puts a missing plugin back", "The X closes a hint for good", "New WordPress websites have all of this on from the start"},
		Href:   "/sites", Button: "Open your websites"},
	{Icon: "scan", Title: "ModSecurity on Rocky Linux and AlmaLinux", Text: "It checks what visitors send in forms. On these systems it works for websites that run on Apache.",
		Points: []string{"Optional: nothing is installed until you turn it on, on the page Services", "Let it only watch for some days before it blocks", "It needs about 35 MB more memory for each website that uses it"},
		Href:   "/services", Button: "Open Services"},
}

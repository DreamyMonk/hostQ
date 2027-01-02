package panel

// newsSlides are the slides of What's new, see welcome.go. Only those of the newest
// release are here: what came before is in the changelog.
var newsSlides = []NewsSlide{
	{Icon: "wordpress", Title: "WordPress updates that go back by themselves", Text: "hostQ updates WordPress, plugins and themes one after the other, and opens some pages of the website after each.",
		Points: []string{"If an update breaks a page, its old version comes back", "The others go on, and you see which one it was", "Update everything makes a backup first"},
		Href:   "/wordpress", Button: "Open WordPress"},
	{Icon: "domains", Title: "A test copy of a WordPress website", Text: "Try a new theme or plugin on a second website with the same files and data, and put it live when it works.",
		Points: []string{"Only people with the password can open it", "It sends no emails and takes no online payments", "Before it goes live, hostQ makes a backup and tells you which orders and comments would be lost"},
		Href:   "/wordpress", Button: "Open WordPress"},
	{Icon: "cache", Title: "Find out what makes a website slow", Text: "The new page Speed of a WordPress website measures its front page without a cache.",
		Points: []string{"See which plugins take time, and how much data a page loads", "Clean deletes expired data and old versions of pages, after a backup", "Three switches make WordPress lighter. All are off until you turn them on"},
		Href:   "/sites", Button: "Open your websites"},
	{Icon: "files", Title: "Code from Git", Text: "For PHP, static, Node.js and Python websites. hostQ fetches the code, installs its packages and runs your own commands.",
		Points: []string{"GitHub, GitLab or another Git server, also with private repositories", "If you want, new versions go online by themselves", "If a version breaks the website, the one from before comes back"},
		Href:   "/sites", Button: "Open your websites"},
	{Icon: "backup", Title: "Build a lost server again", Text: "The new page Export & import puts the settings of all websites and customers in one file that you can read.",
		Points: []string{"Another server makes the websites again from it", "When your backups go to a storage, the newest file is kept there too", "A backup now works on another server without extra steps"},
		Href:   "/export", Button: "Open Export & import"},
	{Icon: "ssl", Title: "Websites without open ports", Text: "For a server at home or behind a router: visitors come through a Cloudflare Tunnel.",
		Points: []string{"One switch on the page Firewall. It is off until you turn it on", "hostQ still sees the real visitors, in logs, limits and blocks", "You need an account at Cloudflare, and your domain there"},
		Href:   "/firewall", Button: "Open Firewall"},
}

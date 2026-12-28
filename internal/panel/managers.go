package panel

import (
	"errors"
	"log"
	"strings"
)

// Every website has somebody who manages it: the administrator, or a customer, who may
// have several. That is about logins only. On the server each website has a Linux user of
// its own (separate.go), also next to other websites of the same customer.

const adminManages = "-" // no customer can have this name

func (a *App) customerNames() (names []string) {
	list, _ := a.readCustomers()
	for _, c := range list {
		names = append(names, c.Username)
	}
	return names
}

// pickedManager checks the choice on the page Add website. It returns "" for the
// administrator.
func (a *App) pickedManager(choice string) (string, error) {
	if choice == adminManages {
		return "", nil
	}
	if choice == "" {
		return "", errors.New("choose who manages the website")
	}
	if _, ok := a.findCustomer(choice); !ok {
		return "", errors.New("there is no customer called " + choice)
	}
	return choice, nil
}

// giveToManager adds a new website to the login of a customer. The website works
// without that too, so a failure is only told.
func (a *App) giveToManager(domain, manager string) (warning string) {
	if manager == "" {
		return ""
	}
	err := a.editCustomer(manager, func(c *Customer) error {
		if !c.owns(domain) {
			c.Sites = append(c.Sites, domain)
		}
		return nil
	})
	if err != nil {
		log.Printf("%s was not given to %s: %v", domain, manager, err)
		return " " + manager + " does not see it yet, because: " + err.Error() + "."
	}
	a.audit("customer.sites", "success", domain+" to "+manager)
	a.syncFileUsers()
	return " " + manager + " can manage it."
}

// withManagers adds the names for the administrator's pages. The list itself is shared,
// so it works on a copy.
func (a *App) withManagers(sites []Site) []Site {
	list, _ := a.readCustomers()
	out := append([]Site{}, sites...)
	for i := range out {
		names := []string{}
		for _, c := range list {
			if c.owns(out[i].Domain) {
				names = append(names, c.Username)
			}
		}
		if out[i].Managers = strings.Join(names, ", "); len(names) == 0 {
			out[i].Managers = "Administrator"
		}
	}
	return out
}

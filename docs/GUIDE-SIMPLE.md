# hostQ guide for everyone

You do not need to know Linux. There are two steps, and you mostly copy and
paste. Plan about half an hour.

If you know servers well, use the [technical guide](GUIDE-TECHNICAL.md) instead.

> This is a beta. Use a new, empty server, and nothing you cannot afford to lose.

**You need:**

- A new server (VPS) with **Ubuntu 24.04** and at least 1 GB of memory. Your
  hosting company gives you its **IP address** and its **root password**.
- A domain, such as `example.com`. You can add it later.

## Step 1: Install

**Open the server.** On Windows, open the app called **PowerShell**. On a Mac, open
**Terminal**. Type this with your own IP address, and press Enter:

```text
ssh root@YOUR-SERVER-IP
```

Type `yes` if it asks whether to continue, then the root password. You will not
see the password while you type. That is normal.

**Install hostQ.** Copy this whole block, paste it, and press Enter:

```bash
apt-get update && apt-get install -y git
git clone --depth 1 https://github.com/DreamyMonk/hostQ.git /opt/hostq
cd /opt/hostq && bash install.sh
```

Type `y` when it asks **Continue?**, then leave the window open until you see
**Setup complete**.

**Save what it shows at the end:** the panel's address, the username and the
password. The password is shown only once.

## Step 2: Set up

**Sign in.** Open the address in your browser. It looks like
`https://YOUR-SERVER-IP:8090`. The browser warns you the first time, because your
server made its own certificate. Choose **Advanced**, then continue.

**Protect the server.** On **Home**, press **Start** next to "Protect this server".
Security setup shows one step at a time and marks what is done. You can stop and go
on later: it is in the menu under **Security**. Do these two first, on
**Account & Access**:

1. Choose **Change password** and pick your own.
2. Under **Two-step login**, choose **Set up**. Add the key to an app on your
   phone, such as Google Authenticator, and type the code it shows.

**Add your website.**

1. Where you bought the domain, create an **A record** that points to your
   server's IP address. This can take a few hours to work everywhere.
2. In hostQ, open **Websites**, choose **Add website**, and type the
   domain.
3. Open the website, choose **Domains & HTTPS**, and install the free certificate.
4. For WordPress, open **WordPress** in the same menu and install it.
5. Open **Backups**. hostQ saves the website every night. Choose a place outside the
   server too, if you have one.

You are done.

## If you use Cloudflare

Open the website and choose **Cloudflare**. Follow the four steps to make a token
and paste it. After that you can do these things without opening Cloudflare:

- **Clear cache**, when visitors still see the old page.
- **Switch to Full (strict)**, when the browser says "too many redirects".
- **Turn on for one hour**, when the website is under attack. Visitors see a short
  check. It turns itself off.
- Change **DNS records**, or point the domain to this server.

## If you want to use FileZilla

1. Open your website and choose **SFTP & FTP**.
2. Type a name, such as `anna`, and press **Add login**.
3. Copy the username and the password. The password is shown only once.
4. In FileZilla, choose **SFTP** as the protocol, and copy the server and port from
   the page.

Your website is in the folder `htdocs`.

## If something goes wrong

| Problem | What to do |
|---|---|
| The whole server has a problem | Open **Server Doctor**. It repairs most things by itself and shows what is left. |
| You want to know at once when something breaks | Open **Alerts** and connect Telegram or email. |
| The website shows an error | Open the website and choose **Site Doctor > Check this website**. It explains the problem and offers a button. |
| The certificate fails | The domain does not point to your server yet. Wait an hour and try again. |
| You forgot the panel password | Connect as in step 1 and run `sudo hostq reset-password`. |
| You lost your phone | Connect as in step 1 and run `sudo hostq 2fa-off`. |
| The panel crashed, or something else is wrong | Open **Send a report** and follow the three steps: say what happened, copy, paste on [GitHub](https://github.com/DreamyMonk/hostQ/issues). hostQ tries to leave out private data. Read the report once before you post it. hostQ never sends anything by itself. |

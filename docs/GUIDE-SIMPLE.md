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
git clone --branch beta --depth 1 https://github.com/DreamyMonk/hostQ.git /opt/hostq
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

**Protect the panel.** Open **Account & Access**:

1. Choose **Change password** and pick your own.
2. Under **Two-step login**, choose **Set up**. Add the key to an app on your
   phone, such as Google Authenticator, and type the code it shows.

**Add your website.**

1. Where you bought the domain, create an **A record** that points to your
   server's IP address. This can take a few hours to work everywhere.
2. In hostQ, open **Websites & Domains**, choose **Add website**, and type the
   domain.
3. Open the website, choose **Domains & SSL**, and install the free certificate.
4. For WordPress, open **Files & databases > WordPress** and install it.
5. Open **Backups** and turn on automatic backups.

You are done.

## If something goes wrong

| Problem | What to do |
|---|---|
| The website shows an error | Open the website and choose **Site Doctor > Check this website**. It explains the problem and offers a button. |
| The certificate fails | The domain does not point to your server yet. Wait an hour and try again. |
| You forgot the panel password | Connect as in step 1 and run `sudo hostq reset-password`. |
| You lost your phone | Connect as in step 1 and run `sudo hostq 2fa-off`. |
| Something else | Open **Help & Diagnostics**, copy the report, and paste it into a [GitHub issue](https://github.com/DreamyMonk/hostQ/issues). It leaves out private data. Read it once before you post it. |

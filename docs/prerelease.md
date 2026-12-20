# Try Oikela on a test computer

Oikela is designed to give you a place for your household’s files and photos
that you control. You can try setting up a home, signing in and checking
your first backup. You can leave Photos for later.

**Use made-up accounts and sample files.** Keep your real photos, documents
and backups where they are. If you already have a test home, ask your
helper before starting again. A new download won’t upgrade it for you.

## Is this the right download for me?

You’ll need a Windows or Linux computer with a 64-bit Intel or AMD processor.
Keep that computer available after setup. You’ll use it to get back in.

You’ll also need a separate test server prepared for Oikela. If someone sent
you this link, ask them which server to use and how to check the download.
If you only have a spare computer and no one has prepared it, **stop here**.
Setup can’t turn a blank computer into a server on its own yet.
[Preparing a test server](install-controller.md) is for the person helping you.

## Download once

1. Open [Oikela releases](https://github.com/baldbandit01/oikela/releases).
   Use the version your helper sent you. Otherwise, look for the highest
   number after `v0.4.0-alpha.`. Read **What changed** and **Before you start**.
2. Under **Assets**, download just the file for your computer.

   | Your computer | File to save |
   | --- | --- |
   | Windows | **Oikela-Setup.exe** |
   | Linux | **oikela-setup-linux-amd64** |

3. Before opening it, [check the file](prerelease-details.md#check-your-download)
   with your helper. If the check fails or your computer blocks the file,
   stop. Leave your security settings on.

## Start setup

1. On Windows, open **Oikela-Setup.exe** from Downloads. On Linux,
   [follow these steps to open Setup](prerelease-details.md#open-setup-on-linux).
2. At **Choose**, type **2** for **Experimental** and press Enter. There’s
   no stable version yet. If you were given a specific version, type **3**
   instead and enter the full version, including the first `v`.
3. At **Private development download?**, press Enter for **No**.
   You don’t need a GitHub account or password for this download.
4. Check the version shown. Write it down for your feedback. If it matches
   what you meant to test, type **y** at **Download and continue?**
5. Setup checks the files and shows where it saved them. Keep both the
   download folder and the separate folder it creates for your installation.
   Confirm only the test server you were given. If the address or proposed
   changes look unfamiliar, stop before approving them.

When Setup shows a browser address and a code, open that address on this
computer. [Follow the five steps from Claim to Welcome](household.md#finish-household-setup).
Keep Setup open while you manage your home.

## Continue and recover

| If you see this | What to do |
| --- | --- |
| No stable release | Reopen Setup and type **2**. |
| Missing OpenSSH | Ask your helper to [check the computer](prerelease-details.md#what-you-need). |
| Download interrupted | Check your connection and free space. Retry the same version. |
| Setup stopped after you approved changes | Keep the folders. [Resume the existing installation](prerelease-details.md#resume-an-installation) with your helper. |
| A password request you didn’t expect or a security warning | Stop and check with your helper before continuing. |

## Tell us how it went

Tell the person who invited you which version you tried, whether you used
Windows or Linux, what you expected and where you needed help. “I didn’t
know which file to pick” is useful feedback. Leave out passwords, setup
codes, server addresses and screenshots with personal details.

[More about verification, offline setup and recovery](prerelease-details.md)

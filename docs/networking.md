# Networking and remote access

## Choose a network

During **Connect**, review the detected bridges, storage, and address claims.
A discovered address or bridge is a suggestion. Confirm the prefix,
gateway, reservations, and authority to use the allocation with the network
owner. Check the intended device-to-service path, including firewalls
outside Proxmox. Retain independent access before reviewing network changes.

Guided setup can exercise independently managed networking and reviewed
managed networking on a prepared Proxmox site. Use address-plan adoption
when the selected profile makes it available and you can verify the
existing allocation. See the [qualification record](controller-enrollment-lab.md)
and [current scope](status.md) for the differences between those paths.

## Verify household HTTPS

In **Make It Yours**, use a stable address for the home. Local-only access
and private remote access do not require exposing a service to the public
internet. The product requirement allows a private household address without
purchasing a public domain. The default trusted-address experience is still
being qualified.

Use the household's intended link on the device that will use it. Check
private DNS resolution, access to the exact hostname over HTTPS, and actual
sign-in. If the browser warns about trust, check the name, certificate and
intended trust profile before continuing. The private CA rehearsal used
preconfigured trust on the test device. See the [addressing decision](decisions/adr-household-addressing-candidates.md)
for current profiles and renewal or recovery considerations.

## Check access from away

For a home with a reviewed, enrolled private relay, open **Access away from
home**. Sign in as the owner and choose **Connect private relay**. From a
separately enrolled device off your home network, open the displayed address,
sign in again, then return and choose **Check access away**. The management
connection and household sign-in remain separate. If the relay is disabled,
confirm local sign-in still works. Verify the access of any device you revoke
using the applicable provider's controls.

The [relay qualification](controller-enrollment-lab.md#private-owner-sign-in-through-an-enrolled-relay)
exercised isolated carrier NAT, exact household HTTPS origins, peer denial,
and local access when the relay was disabled. It does not establish support
for every ISP, mobile client, or network topology. Native-device onboarding,
loss and replacement, and broader trust profiles remain open.

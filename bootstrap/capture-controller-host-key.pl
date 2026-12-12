#!/usr/bin/env perl
# Read only the Cloud-Init public host-key block from the VM's local serial socket.
use strict;
use warnings;
use IO::Socket::UNIX;
use Socket qw(SOCK_STREAM);
use Time::HiRes qw(sleep);

my ($socket_path, $timeout) = @ARGV;
die "usage: capture-controller-host-key.pl SOCKET TIMEOUT_SECONDS\n"
    unless defined($socket_path) && defined($timeout) && $timeout =~ /^[1-9][0-9]*$/;

local $SIG{ALRM} = sub { die "timed out waiting for the controller's public host key\n" };
alarm($timeout);
my $socket;
while (!$socket) {
    $socket = IO::Socket::UNIX->new(Type => SOCK_STREAM, Peer => $socket_path);
    sleep(0.1) unless $socket;
}

my ($in_block, $host_key) = (0, undef);
while (defined(my $line = <$socket>)) {
    $line =~ s/[\r\n]+$//;
    if ($line eq '-----BEGIN SSH HOST KEY KEYS-----') {
        die "unexpected repeated host key block\n" if $in_block;
        $in_block = 1;
        next;
    }
    next unless $in_block;

    if ($line eq '-----END SSH HOST KEY KEYS-----') {
        die "controller did not emit an ED25519 host public key\n" unless defined $host_key;
        print "$host_key\n";
        exit 0;
    }
    if ($line =~ /^(ssh-ed25519 [A-Za-z0-9+\/]+={0,2})(?: .*)?$/) {
        die "controller emitted multiple ED25519 host keys\n" if defined $host_key;
        $host_key = $1;
    }
}
die "controller serial connection closed before the host key block completed\n";

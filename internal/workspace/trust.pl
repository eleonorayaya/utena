use strict; use warnings;
use JSON::PP; use Time::HiRes (); use Fcntl; use IO::Handle;
my ($f,$p)=@ARGV;
utf8::decode($p);
my $enc=JSON::PP->new->allow_nonref->ascii->encode($p);
my $codec=JSON::PP->new->canonical;
for my $try (1..5) {
  open(my $in,'<:raw',$f) or exit 20;
  my @st=Time::HiRes::stat($in);
  my $raw=do { local $/; <$in> };
  close $in;
  my $d=eval { $codec->decode($raw) };
  exit 21 unless ref($d) eq 'HASH' && ref($d->{projects}) eq 'HASH';
  my $e=$d->{projects}{$p};
  exit 21 if defined($e) && ref($e) ne 'HASH';
  exit 0 if defined($e) && $e->{hasTrustDialogAccepted};
  my $new=$raw;
  if (defined $e) {
    if (exists $e->{hasTrustDialogAccepted}) {
      $new=~s/(\n    \Q$enc\E: \{.*?)"hasTrustDialogAccepted": false(.*?\n    \})/$1"hasTrustDialogAccepted": true$2/s or exit 21;
    } elsif (%$e) {
      $new=~s/(\n    \Q$enc\E: \{)/$1\n      "hasTrustDialogAccepted": true,/ or exit 21;
    } else {
      $new=~s/(\n    \Q$enc\E: )\{\s*\}/$1\{\n      "hasTrustDialogAccepted": true\n    \}/ or exit 21;
    }
  } else {
    my $ent="\n    $enc: {\n      \"hasTrustDialogAccepted\": true\n    }";
    if (%{$d->{projects}}) { $new=~s/(\n  "projects": \{)/$1$ent,/ or exit 21; }
    else { $new=~s/(\n  "projects": )\{\}/$1\{$ent\n  \}/ or exit 21; }
  }
  my $chk=eval { $codec->decode($new) };
  exit 21 unless ref($chk) eq 'HASH';
  $d->{projects}{$p}{hasTrustDialogAccepted}=JSON::PP::true;
  exit 21 unless $codec->encode($d) eq $codec->encode($chk) && $chk->{projects}{$p}{hasTrustDialogAccepted};
  my $tmp="$f.utena.$$";
  sysopen(my $out,$tmp,O_WRONLY|O_CREAT|O_EXCL,0600) or exit 22;
  binmode $out;
  my $ok=print $out $new; $ok&&=$out->flush; $ok&&=$out->sync; $ok&&=close $out;
  $ok&&=chmod($st[2]&07777,$tmp);
  unless ($ok) { unlink $tmp; exit 22 }
  my @now=Time::HiRes::stat($f);
  if (!@now || $now[1]!=$st[1] || $now[7]!=$st[7] || $now[9]!=$st[9]) { unlink $tmp; next }
  rename($tmp,$f) or do { unlink $tmp; exit 22 };
  exit 0;
}
exit 23;

# Prints the one --settings value: every checkout's .claude/settings.json, merged, plus "tui":"default".
# Arguments: the checkout paths. Run as: perl -e "$program" CHECKOUT...
use strict; use warnings;
use JSON::PP;

my $c = JSON::PP->new->canonical;
my (%leaf, @order);

# A few safety keys take the stricter value when checkouts disagree; every other
# disagreement takes the first checkout's value. Values are canonical JSON ("[true]").
my %stricter = (
    join("\x1f", "sandbox", "enabled")                      => sub { (grep { $_ eq '[true]' } @_)[0] },
    join("\x1f", "permissions", "defaultMode")              => sub { (grep { $_ ne '["bypassPermissions"]' } @_)[0] },
    join("\x1f", "permissions", "disableBypassPermissionsMode") => sub { (grep { $_ eq '["disable"]' } @_)[0] },
);

# Relative paths in path-based rules name the checkout the file came from, so each is made absolute
# (the files are read from the workspace root, where "./x" would point at the root). Permission rules
# for file tools take "//" plus the path for an absolute one; sandbox filesystem entries take a plain one.
# Only a leading "./" (and "." in a sandbox list) is rewritten. A bare path, a "/"-anchored one and a
# gitignore-style pattern ("*.env", "**/x") still resolve against the root, because rewriting them would
# mean guessing what a pattern anchors to. The path is put in as it is: a checkout path with a glob
# character ("*", "?", "[", "{") would read as a pattern; checkout names are [a-z0-9-] and only the
# host's home path could carry one.
sub anchor_paths {
    my ($x, $abs) = @_;
    my $perm = ref $x->{permissions} eq 'HASH' ? $x->{permissions} : {};
    for my $kind (qw(allow deny ask)) {
        next unless ref $perm->{$kind} eq 'ARRAY';
        for (@{ $perm->{$kind} }) {
            next if ref $_;
            s{^((?:Read|Edit|Write|MultiEdit|NotebookEdit)\()\./(.*)\)$}{$1/$abs/$2)}s;
        }
    }
    my $fs = ref $x->{sandbox} eq 'HASH' && ref $x->{sandbox}{filesystem} eq 'HASH' ? $x->{sandbox}{filesystem} : {};
    for my $kind (qw(allowWrite denyWrite allowRead denyRead)) {
        next unless ref $fs->{$kind} eq 'ARRAY';
        for (@{ $fs->{$kind} }) {
            next if ref $_;
            $_ = $abs if $_ eq '.';
            s{^\./(.*)$}{$abs/$1}s;
        }
    }
}

# Objects merge key by key, arrays are unioned (also sandbox excludedCommands and every allow list: the
# stricter-wins rule below is for the three scalar safety keys only), any other value (or a clash of types) keeps $a's.
sub merge {
    my ($a, $b) = @_;
    if (ref $a eq 'HASH' && ref $b eq 'HASH') {
        $a->{$_} = exists $a->{$_} ? merge($a->{$_}, $b->{$_}) : $b->{$_} for keys %$b;
        return $a;
    }
    if (ref $a eq 'ARRAY' && ref $b eq 'ARRAY') {
        my %seen = map { $c->encode([$_]) => 1 } @$a;
        return [@$a, grep { !$seen{$c->encode([$_])}++ } @$b];
    }
    return $a;
}

# Records every scalar of one file under its path, to find disagreements afterwards.
sub flat {
    my ($v, $path, $name) = @_;
    if (ref $v eq 'HASH') { flat($v->{$_}, [@$path, $_], $name) for keys %$v }
    elsif (ref $v ne 'ARRAY') { $leaf{join "\x1f", @$path}{$name} = $c->encode([$v]) }
}

my $out = {};
for my $dir (sort @ARGV) {
    my $file = "$dir/.claude/settings.json";
    -f $file or next;
    open my $fh, '<', $file or do { warn "utena: $file is not applied (cannot read it)\n"; next };
    my $text = do { local $/; <$fh> };
    # Conflicts are judged on the file as written, so a value that is the same template in two repos is no conflict.
    my $written = eval { decode_json($text) };
    # Each file's project directory is its own checkout.
    my $q = $dir;
    utf8::decode($q);
    $q = $c->encode([$q]);
    $q =~ s/^\["|"\]$//g;
    $text =~ s/\$\{CLAUDE_PROJECT_DIR\}|\$CLAUDE_PROJECT_DIR\b/$q/g;
    my $x = eval { decode_json($text) };
    ref $x eq 'HASH' or do { warn "utena: $file is not applied (not a JSON object)\n"; next };
    (my $name = $dir) =~ s{.*/}{};
    my $abs = $dir;
    utf8::decode($abs);
    anchor_paths($x, $abs);
    push @order, $name;
    flat($written, [], $name);
    $out = merge($out, $x);
}

for my $key (sort keys %leaf) {
    next if $key eq 'tui';
    my %by = %{ $leaf{$key} };
    my @names = grep { exists $by{$_} } @order;
    my %distinct = map { $by{$_} => 1 } @names;
    next if keys %distinct < 2;
    my $first = $by{$names[0]};
    my $pick = $stricter{$key} ? ($stricter{$key}->(map { $by{$_} } @names) // $first) : $first;
    my @path = split /\x1f/, $key;
    warn sprintf "utena: settings conflict on %s: %s; using %s%s\n", join('.', @path),
        join(', ', map { "$_ has " . substr($by{$_}, 1, -1) } @names), substr($pick, 1, -1),
        $pick ne $first ? ' (safety rule)' : " (first checkout's)";
    next if $pick eq $first;
    my $h = $out;
    $h = ref $h eq 'HASH' ? $h->{$_} : undef for @path[0 .. $#path - 1];
    $h->{$path[-1]} = $c->decode($pick)->[0] if ref $h eq 'HASH';
}

$out->{tui} = 'default';
print encode_json($out);

# Writes the workspace's settings file: every checkout's .claude/settings.json, merged, plus utena's fixed part.
# Arguments: the fixed part as JSON (env and hooks), the file to write, the checkout paths.
# Run as: perl -e "$program" FIXED FILE CHECKOUT...
use strict; use warnings;
use JSON::PP;
use Cwd ();

my $c = JSON::PP->new->canonical;
my $fixed = decode_json(shift @ARGV);
my $dest = shift @ARGV;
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

# A checkout made by "workspace checkout" is a worktree of a bare repo under $HOME/utena/repos, and
# the sandbox refuses writes to that repo. Its shared dir is derived from the .git file, never from git
# (the files git would read are agent-writable), and accepted only inside that tree. Returns the
# sandbox entries, or nothing for a plain folder or clone (no .git file) or a refused one (with a line).
my $repos;
sub git_entries {
    my ($dir) = @_;
    -f "$dir/.git" or return;
    my $refuse = sub { warn "utena: $dir: git dir not allowed ($_[0])\n"; return };
    open my $fh, '<', "$dir/.git" or return $refuse->('cannot read .git');
    my @lines = <$fh>;
    close $fh;
    @lines == 1 && $lines[0] =~ /^gitdir: (.+?)\r?\n?\z/ or return $refuse->('.git is not one gitdir line');
    my $path = $1;
    $path = "$dir/$path" unless $path =~ m{^/};
    unless (defined $repos) {
        my $home = $ENV{HOME};
        $repos = defined $home && length $home ? (Cwd::realpath("$home/utena/repos") // '') : '';
    }
    length $repos or return $refuse->('HOME has no utena/repos');
    my $git = Cwd::realpath($path);
    defined $git or return $refuse->('cannot resolve it');
    $git =~ m{^\Q$repos\E/([^/]+\.git)/worktrees/[^/]+\z} or return $refuse->("outside $repos");
    # JSON::PP's encode_json encodes characters to UTF-8, so these byte strings are decoded first (as $abs is).
    my @entries = ("$repos/$1", $git);
    utf8::decode($_) for @entries;
    return @entries;
}

sub add_entries {
    my ($x, $common, $git) = @_;
    $x->{sandbox} = {} unless ref $x->{sandbox} eq 'HASH';
    my $fs = $x->{sandbox}{filesystem} = ref $x->{sandbox}{filesystem} eq 'HASH' ? $x->{sandbox}{filesystem} : {};
    my %add = (allowWrite => [$common], denyWrite => ["$common/hooks", "$common/config", "$git/config.worktree"]);
    for my $kind (sort keys %add) {
        $fs->{$kind} = [] unless ref $fs->{$kind} eq 'ARRAY';
        push @{ $fs->{$kind} }, @{ $add{$kind} };
    }
}

# A checkout's settings file as a hash, or nothing (with a line when the file is there but unusable).
sub settings_of {
    my ($dir) = @_;
    my $file = "$dir/.claude/settings.json";
    -f $file or return;
    open my $fh, '<', $file or do { warn "utena: $file is not applied (cannot read it)\n"; return };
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
    ref $x eq 'HASH' or do { warn "utena: $file is not applied (not a JSON object)\n"; return };
    return ($x, $written);
}

my $out = {};
for my $dir (sort @ARGV) {
    my ($x, $written) = settings_of($dir);
    my @git = git_entries($dir);
    next unless $x || @git;
    my $abs = $dir;
    utf8::decode($abs);
    if ($x) {
        anchor_paths($x, $abs);
        (my $name = $dir) =~ s{.*/}{};
        push @order, $name;
        flat($written, [], $name);
    } else {
        $x = {};
    }
    add_entries($x, @git) if @git;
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

# The fixed part: its hooks follow the checkouts' own (utena's SessionStart hook fetches the agent's identity
# token when a session starts), its env wins, and every checkout is an additional directory.
my $hooks = $out->{hooks} = ref $out->{hooks} eq 'HASH' ? $out->{hooks} : {};
for my $event (sort keys %{ $fixed->{hooks} // {} }) {
    $hooks->{$event} = [] unless ref $hooks->{$event} eq 'ARRAY';
    push @{ $hooks->{$event} }, @{ $fixed->{hooks}{$event} };
}
$out->{env} = {} unless ref $out->{env} eq 'HASH';
$out->{env}{$_} = $fixed->{env}{$_} for keys %{ $fixed->{env} // {} };
my @dirs = sort @ARGV;
utf8::decode($_) for @dirs;
$out->{permissions} = {} unless ref $out->{permissions} eq 'HASH';
my $extra = $out->{permissions}{additionalDirectories};
$out->{permissions}{additionalDirectories} = merge(ref $extra eq 'ARRAY' ? $extra : [], \@dirs);

# The file is utena's: an agent may not write it, by a permission rule and by the sandbox. It takes
# effect at the next start; the file an agent could change is the one the next agent reads.
my $self = $dest;
utf8::decode($self);
$out->{permissions}{deny} = [] unless ref $out->{permissions}{deny} eq 'ARRAY';
push @{ $out->{permissions}{deny} }, "Edit(/$self)";
$out->{sandbox} = {} unless ref $out->{sandbox} eq 'HASH';
my $fs = $out->{sandbox}{filesystem} = ref $out->{sandbox}{filesystem} eq 'HASH' ? $out->{sandbox}{filesystem} : {};
$fs->{denyWrite} = [] unless ref $fs->{denyWrite} eq 'ARRAY';
push @{ $fs->{denyWrite} }, $self;

$out->{tui} = 'default';

# Written to a temporary file in the same folder and renamed, so a launch never reads half a file.
my $tmp = "$dest.$$";
open my $fh, '>', $tmp or exit 22;
my $ok = print $fh encode_json($out);
$ok &&= close $fh;
$ok &&= rename $tmp, $dest;
unless ($ok) { unlink $tmp; exit 22 }

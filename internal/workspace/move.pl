# Moves one conversation's file from each checkout's Claude folder to the workspace root's, so a
# resume from the root finds it where Claude looks for the root's own conversations. Only agents
# started in a checkout (#225) have such files; once none are left this program does nothing.
# Arguments: Claude's projects folder, the conversation id, the root, then the checkouts.
use strict; use warnings;
use Cwd 'realpath';

my ($projects, $id, $root, @checkouts) = @ARGV;

# Claude's folder name for a directory: its physical path, every other character a dash.
sub folder {
    my $p = realpath(shift);
    utf8::decode($p);
    $p =~ s/[^A-Za-z0-9]/-/g;
    return "$projects/$p";
}

my $to = folder($root);
for my $dir (sort @checkouts) {
    my $from = folder($dir);
    -f "$from/$id.jsonl" && !-e "$to/$id.jsonl" or next;
    -d $to || mkdir $to or next;
    rename "$from/$id.jsonl", "$to/$id.jsonl" and -d "$from/$id" and rename "$from/$id", "$to/$id";
}

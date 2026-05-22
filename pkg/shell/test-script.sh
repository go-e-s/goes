#!/bin/goes sh
echo hello world
echo escaped\ space
echo escaped\
newline
echo continued \
line
echo alternate\
 continuation
echo 'single quote'
echo "double quote"
echo compound; echo list
echo compound && echo and
false || echo compound or
msg=`echo -n back quote` echo $msg assignment
msg=$(echo -n command output) echo $msg assignment
echo braced var expansion ${USER}
echo expression expansion $((1 + 2))
echo expression $((1 + 2)):prefix
echo expression suffix:$((1 + 2))
cat <<EOF
here doc
EOF
cat <<-EOF
	indented here doc
EOF
cat <<\EOF
quoted here doc ${USER}
EOF
cat <<-\EOF
	indented and quoted here doc ${USER}
EOF
if true; then echo inline if-then; fi
if true; then
	echo if-then
fi
if false; then
	echo not-then
else
	echo if-else
fi
if false; then
	echo not-then-again
elif true; then
	echo if-elif
fi
if false; then
	echo not-then-again
elif false; then
	echo and-not-elif
else
	echo if-elif-else
fi
hello() {
	echo echo-function $@
}
hello_user() {
	echo echo-user-function...
	echo ${USER}
}
hello_if_true() {
	if true
	then
		echo if-then function
	fi
}
hello_if_true_then() {
	if true; then
		echo if-then-inline function
	fi
}
for i in 1 2 3; do
	echo for-in $i
done
for ((i = 1; i <= 3; i++))
do
	echo for-expression $i
done
while false; do
	echo while-false
done
until true; do
	echo until-true
done
who | fgrep -f <(print -l nobody root daemon)
diff -y =(ls) =(ls -F)	# process substitution
case $USER in
[jJ]?y | [kK]*) echo hello $USER;;
[lL]*) echo bon jour $USER
esac
case $USER in
[mM]* | [nN]*) echo hello $USER;;
o*) echo bon jour $USER;;
esac
() {
	echo anonymous $@ function
} paren
function {
	echo anonymous $@ function
} brace
# UNSUPPORTED sub-shell functions () ( echo anonymous $@ function; ) sub-shell
declare -i i=0
while ((i < 3))
do
	echo $((i++))
done
i=0; while ((i < 3)) echo $(i++)
i=0; while ((i < 3)); do echo $(i++); done

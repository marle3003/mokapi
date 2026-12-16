FROM ubuntu:resolute@sha256:a8417def3fc37c2d8cf513fe69ef871d415a45a27847779fae461c5047710edd

ADD mokapi /usr/local/bin/mokapi

ENTRYPOINT ["mokapi"]
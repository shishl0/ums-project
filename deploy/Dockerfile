# Image for the demo server. demo.sh builds the Linux binary on the developer's machine,
# so the server needs no Go toolchain. The image holds that one file and the WSP data
# that is allowed on the server: see the list in demo.sh.
FROM scratch
COPY project-ums /project-ums
COPY wsp /wsp
USER 65534:65534
EXPOSE 8080
ENTRYPOINT ["/project-ums"]
